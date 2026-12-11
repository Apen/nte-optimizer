package scanner

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestCompareObservationDistinguishesLateDataFromStreamLoss(t *testing.T) {
	const updateTime = 500
	cutoff := time.Unix(updateTime, 0)
	key := flowKey{src: "192.168.0.2", sport: 51000, dst: "198.51.100.1", dport: 30031}
	frame := udpFrame(t, key.src, key.dst, key.sport, key.dport, []byte{1})
	packets := []packet{
		{ts: updateTime - 1, data: frame},
		{ts: updateTime, data: frame},
		{ts: updateTime + 1, data: frame},
	}
	base := completeUDPTestReport()
	base.Flow = "test flow"
	base.Resources = []resourceItem{{ID: itemNetID{Serial: 1}, Quantity: 1}}
	updated := base
	updated.Resources = []resourceItem{{ID: itemNetID{Serial: 1}, Quantity: 2}}
	stale := base
	stale.Resources = nil
	decode := func(context.Context, udpFlow) (udpReport, error) { return base, nil }
	for _, tt := range []struct {
		name       string
		live, full udpReport
		wantCode   string
		wantCounts map[string]int
	}{
		{"late update at the same record count", base, updated, "observation_late_data", map[string]int{"resources": 1}},
		{"different live stream and no late update", stale, base, "observation_no_late_data", map[string]int{"observation_stream_difference": 1}},
		{"both differences", stale, updated, "observation_late_data", map[string]int{"resources": 1, "observation_stream_difference": 1}},
		{"unchanged", base, base, "observation_no_late_data", map[string]int{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gotCode, gotCounts := compareObservation(t.Context(), observationCandidate{cutoff: cutoff, flow: key, report: tt.live}, packets, tt.full, decode)
			if gotCode != tt.wantCode || !reflect.DeepEqual(gotCounts, tt.wantCounts) {
				t.Fatalf("got %s %+v, want %s %+v", gotCode, gotCounts, tt.wantCode, tt.wantCounts)
			}
		})
	}
}

func TestCompareObservationStopsAtCandidateTime(t *testing.T) {
	key := flowKey{src: "192.168.0.2", sport: 51000, dst: "198.51.100.1", dport: 30031}
	frame := udpFrame(t, key.src, key.dst, key.sport, key.dport, []byte{1})
	packets := []packet{{ts: 10, data: frame}, {ts: 11, data: frame}, {ts: 12, data: frame}}
	report := completeUDPTestReport()
	report.Flow = "same flow"
	decode := func(_ context.Context, flow udpFlow) (udpReport, error) {
		if len(flow.packets) != 2 || flow.packets[1].ts != 11 {
			t.Fatalf("wrong prefix packet count: %d", len(flow.packets))
		}
		return report, nil
	}
	code, _ := compareObservation(t.Context(), observationCandidate{
		cutoff: time.Unix(11, 0), flow: key, report: report,
	}, packets, report, decode)
	if code != "observation_no_late_data" {
		t.Fatalf("unexpected result: %s", code)
	}
}
