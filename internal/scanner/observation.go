package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"

	"nte-optimizer/internal/scanlog"
	unreal "nte-optimizer/internal/scanner/unreal"
)

const observationQuiet = 2 * time.Second

// Fingerprint only the invariant part of the observed client message pair.
// The companion varies across captures. Require both in the same datagram.
const observationStartFingerprint = "afb1a1ab613ab13b702c0b7ded7c4019e78a4fd6e49ed475a47bcf187a6834d4"

type observationStream struct {
	packets <-chan packet
	ended   <-chan struct{}
	dropped func() bool
	stop    func()
}

type observationDecoder func(context.Context, udpFlow) (udpReport, error)

type observationCandidate struct {
	cutoff         time.Time
	decodeDuration time.Duration
	flow           flowKey
	report         udpReport
	err            error
}

type loginObservation struct {
	stop   func()
	result <-chan observationCandidate
}

func startLoginObservation(ctx context.Context, resourcePath string, decode observationDecoder, log func(string, map[string]int)) loginObservation {
	resources, err := loadResourceCatalog(resourcePath)
	if err != nil {
		log("observation_unavailable", nil)
		return loginObservation{}
	}
	ready := time.Now()
	stream, err := openObservationStream()
	if err != nil {
		log("observation_unavailable", nil)
		return loginObservation{}
	}
	ended := make(chan struct{})
	stream.ended = ended
	stop := sync.OnceFunc(func() {
		close(ended)
		stream.stop()
	})
	result := make(chan observationCandidate, 1)
	log("observation_listening", nil)
	go func() {
		candidate := observeLogin(ctx, stream, ready, resources, decode, log)
		stop()
		if stream.dropped() {
			log("observation_stream_loss", nil)
		}
		result <- candidate
	}()
	return loginObservation{stop: stop, result: result}
}

func (o loginObservation) finish(ctx context.Context, packets []packet, full udpReport, decode observationDecoder, log func(string, map[string]int)) {
	if o.result == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case candidate := <-o.result:
		start := time.Now()
		code, counts := compareObservation(ctx, candidate, packets, full, decode)
		if code != "" {
			if counts == nil {
				counts = make(map[string]int)
			}
			counts["observation_compare_ms"] = int(time.Since(start).Milliseconds())
			log(code, counts)
		}
	case <-ctx.Done():
		log("observation_decode_failed", nil)
	}
}

func observationTimestamp(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}

func observationStart(bunches []unreal.Bunch) bool {
	var fixed, companion bool
	for _, bunch := range bunches {
		if bunch.Channel != 4 || bunch.Partial {
			continue
		}
		switch bunch.DataBits {
		case 350:
			hash := sha256.Sum256(bunch.Data)
			fixed = fixed || hex.EncodeToString(hash[:]) == observationStartFingerprint
		case 1649:
			companion = true
		}
	}
	return fixed && companion
}

func observeLogin(ctx context.Context, stream observationStream, ready time.Time, resources *resourceCatalog, decode observationDecoder, log func(string, map[string]int)) observationCandidate {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	packets := stream.packets
	results := make(chan observationCandidate, 1)
	var retained []packet
	var retainedBytes int
	var server flowKey
	var activity time.Time
	var progress, evaluated int
	var evaluating bool
	seen := map[itemNetID]resourceItem{}
	elapsed := func(t time.Time) int { return int(t.Sub(ready).Milliseconds()) }
	for packets != nil || evaluating {
		select {
		case <-ctx.Done():
			return observationCandidate{}
		case p, ok := <-packets:
			if !ok {
				packets = nil
				continue
			}
			for key, flow := range collectUDPFlows([]packet{p}, 0, nil) {
				if server != (flowKey{}) && key != server {
					continue
				}
				if retainedBytes+len(p.data) > 32<<20 || len(retained) >= 65536 {
					log("observation_overflow", nil)
					return observationCandidate{}
				}
				retained = append(retained, p)
				retainedBytes += len(p.data)
				payload := flow.packets[0].data
				if server == (flowKey{}) && len(payload)*8 < 350+1649 {
					continue
				}
				bunches, parsed := unreal.ParsePacket(payload)
				if server == (flowKey{}) {
					if observationStart(bunches) {
						server = flowKey{key.dst, key.dport, key.src, key.sport}
						activity = time.Now()
						log("observation_anchor", map[string]int{"observation_elapsed_ms": elapsed(activity)})
					}
					continue
				}
				for _, item := range parseResources(payload, len(payload)*8, resources, nil) {
					if previous, ok := seen[item.ID]; !ok || previous != item {
						seen[item.ID] = item
						parsed = true
					}
				}
				if parsed {
					activity = time.Now()
					progress++
				}
			}
		case now := <-tick.C:
			if packets == nil || evaluating || progress == evaluated || now.Sub(activity) < observationQuiet || len(packets) != 0 {
				continue
			}
			select {
			case <-stream.ended:
				continue
			default:
			}
			snapshot := slices.Clone(retained)
			evaluating, evaluated = true, progress
			go func(cutoff time.Time, key flowKey) {
				start := time.Now()
				flow := collectUDPFlows(dedupe(snapshot), 0, nil)[key]
				report, err := decode(ctx, flow)
				results <- observationCandidate{cutoff: cutoff, decodeDuration: time.Since(start), flow: key, report: report, err: err}
			}(now, server)
		case result := <-results:
			evaluating = false
			if result.err != nil {
				log("observation_decode_failed", nil)
				return observationCandidate{}
			}
			if result.report.hasRequiredAccountData() {
				log("observation_cutoff", map[string]int{
					"observation_elapsed_ms": elapsed(result.cutoff),
					"observation_decode_ms":  int(result.decodeDuration.Milliseconds()),
				})
				return result
			}
		}
	}
	code := "observation_no_cutoff"
	if server == (flowKey{}) {
		code = "observation_no_anchor"
	}
	log(code, nil)
	return observationCandidate{}
}

func compareObservation(ctx context.Context, candidate observationCandidate, packets []packet, full udpReport, decode observationDecoder) (string, map[string]int) {
	if candidate.cutoff.IsZero() {
		return "", nil
	}
	if !full.hasRequiredAccountData() || candidate.report.Flow != full.Flow {
		return "observation_incomparable", nil
	}
	cutoff := observationTimestamp(candidate.cutoff)
	end := sort.Search(len(packets), func(i int) bool { return packets[i].ts > cutoff })
	if end == 0 {
		return "observation_incomparable", nil
	}
	flow := collectUDPFlows(packets[:end], 0, nil)[candidate.flow]
	if len(flow.packets) == 0 {
		return "observation_incomparable", nil
	}
	prefix, err := decode(ctx, flow)
	if err != nil {
		return "observation_decode_failed", nil
	}
	late := observationChanges(prefix, full)
	if len(observationChanges(candidate.report, prefix)) != 0 {
		late["observation_stream_difference"] = 1
	}
	for key, value := range late {
		if key != "observation_stream_difference" && value > 0 {
			return "observation_late_data", late
		}
	}
	return "observation_no_late_data", late
}

func observationChanges(before, after udpReport) map[string]int {
	counts := make(map[string]int)
	for _, change := range []struct {
		key   string
		count int
	}{
		{"equipment", changedObservations(before.Items, after.Items, func(item inventoryItem) itemNetID { return item.ID })},
		{"arcs", changedObservations(before.Weapons, after.Weapons, func(item weaponItem) itemNetID { return item.ID })},
		{"characters", changedObservations(before.Characters, after.Characters, func(item characterItem) uint32 { return item.CharacterID })},
		{"resources", changedObservations(before.Resources, after.Resources, func(item resourceItem) itemNetID { return item.ID })},
	} {
		if change.count != 0 {
			counts[change.key] = change.count
		}
	}
	if !reflect.DeepEqual(before.FurnitureLevels, after.FurnitureLevels) {
		counts["observation_furniture_changed"] = 1
	}
	if !reflect.DeepEqual(before.PukaTrainingRank, after.PukaTrainingRank) {
		counts["observation_puka_changed"] = 1
	}
	return counts
}

func changedObservations[T any, K comparable](before, after []T, key func(T) K) int {
	pending := make(map[K]T, len(before))
	for _, record := range before {
		pending[key(record)] = record
	}
	changes := 0
	for _, record := range after {
		id := key(record)
		if previous, ok := pending[id]; !ok || !reflect.DeepEqual(previous, record) {
			changes++
		}
		delete(pending, id)
	}
	return changes + len(pending)
}

func observationLogger(path string) func(string, map[string]int) {
	return func(code string, counts map[string]int) {
		if err := scanlog.AppendWithCode(path, "scan_observation", "complete", code, counts); err != nil {
			fmt.Fprintln(os.Stderr, "scan observation diagnostic:", err)
		}
	}
}
