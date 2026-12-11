package scanner

import (
	"context"
	"errors"
	"fmt"

	"nte-optimizer/internal/scanlog"
)

type completedMessage struct {
	data    []byte
	bits    int
	exports bool
	channel uint32
}

func (r udpReport) hasRequiredAccountData() bool {
	return r.DecodedItems > 0 && len(r.Characters) > 0 && len(r.Weapons) > 0
}

func analyzeUDP(ctx context.Context, ps []packet, port uint16, dumpDir, catalogPath, characterCatalogPath, forkCatalogPath, resourceCatalogPath string, probeCharacters, guided bool, writeDiagnostic func(scanlog.Event) error) (udpReport, error) {
	if err := ctx.Err(); err != nil {
		return udpReport{}, err
	}
	filter := udpFilterCounts{}
	flows := collectUDPFlows(ps, port, &filter)
	primary := selectPrimaryUDPFlow(flows)
	decode := func(flow udpFlow, dump string, diagnostic func(scanlog.Event) error) (udpReport, error) {
		return analyzeUDPFlow(ctx, flow, dump, catalogPath, characterCatalogPath, forkCatalogPath, resourceCatalogPath, probeCharacters, diagnostic)
	}
	if !guided {
		return decode(primary, dumpDir, writeDiagnostic)
	}
	selection := udpReport{writeDiagnostic: writeDiagnostic}
	selection.diagnostic("decode_udp_filter", "complete", "", filter.counts())
	if selection.diagnosticErr != nil {
		return udpReport{}, selection.diagnosticErr
	}
	initial, err := decode(primary, "", writeDiagnostic)
	if err != nil {
		return initial, err
	}
	selected, result, err := recoverUDPFlow(ctx, flows, primary, initial, func(flow udpFlow, diagnostic func(scanlog.Event) error) (udpReport, error) {
		return decode(flow, "", diagnostic)
	})
	if err != nil {
		return result, err
	}
	if selected.key != primary.key && writeDiagnostic != nil {
		for _, event := range result.Diagnostics {
			if isRecordDomain(event.Stage) {
				continue
			}
			if err := writeDiagnostic(event); err != nil {
				return result, err
			}
		}
	}
	// Generate optional dumps only for the flow whose report will be returned.
	if dumpDir != "" {
		_, err = decode(selected, dumpDir, nil)
	}
	return result, err
}

func recoverUDPFlow(ctx context.Context, flows map[flowKey]udpFlow, primary udpFlow, initial udpReport, decode func(udpFlow, func(scanlog.Event) error) (udpReport, error)) (udpFlow, udpReport, error) {
	if initial.hasRequiredAccountData() {
		return primary, initial, ctx.Err()
	}
	candidates, eligible, err := rankUDPRecoveryFlows(ctx, flows, primary.key)
	if err != nil {
		return primary, initial, err
	}
	initial.diagnostic("decode_udp_recovery", "started", "udp_recovery_selection", map[string]int{
		"udp_flows": len(flows), "udp_recovery_eligible": eligible, "udp_recovery_scheduled": len(candidates),
	})
	if initial.diagnosticErr != nil {
		return primary, initial, initial.diagnosticErr
	}
	for index, candidate := range candidates {
		attempt := index + 1
		initial.diagnostic("decode_udp_recovery_attempt", "started", "", map[string]int{
			"udp_recovery_attempt": attempt, "udp_packets": len(candidate.packets),
		})
		if initial.diagnosticErr != nil {
			return primary, initial, initial.diagnosticErr
		}
		result, err := decode(candidate, func(event scanlog.Event) error {
			if !isRecordDomain(event.Stage) {
				return nil
			}
			counts := make(map[string]int, len(event.Counts)+3)
			for key, count := range event.Counts {
				counts[key] = count
			}
			counts["udp_recovery_attempt"] = attempt
			if event.Status == "complete" || event.Status == "partial" {
				counts["candidates"] = event.Counts["candidates"]
				counts["accepted_sightings"] = event.Counts["accepted_sightings"]
			}
			event.Counts = counts
			if initial.writeDiagnostic != nil {
				return initial.writeDiagnostic(event)
			}
			return nil
		})
		if err != nil {
			initial.diagnostic("decode_udp_recovery_attempt", "failed", "decode_failed", map[string]int{"udp_recovery_attempt": attempt})
			return primary, initial, errors.Join(err, initial.diagnosticErr)
		}
		complete := result.hasRequiredAccountData()
		status := "rejected"
		if complete {
			status = "complete"
		}
		counts := result.structureCounts()
		counts["udp_recovery_attempt"] = index + 1
		counts["udp_packets"] = result.Packets
		counts["unreal_packets"] = result.UnrealPackets
		counts["equipment"] = result.DecodedItems
		counts["characters"] = len(result.Characters)
		counts["arcs"] = len(result.Weapons)
		counts["resources"] = len(result.Resources)
		initial.diagnostic("decode_udp_recovery_attempt", status, "", counts)
		if initial.diagnosticErr != nil {
			return primary, initial, initial.diagnosticErr
		}
		if complete {
			return candidate, result, nil
		}
	}
	return primary, initial, ctx.Err()
}

func analyzeUDPFlow(ctx context.Context, flow udpFlow, dumpDir, catalogPath, characterCatalogPath, forkCatalogPath, resourceCatalogPath string, probeCharacters bool, writeDiagnostic func(scanlog.Event) error) (udpReport, error) {
	if err := ctx.Err(); err != nil {
		return udpReport{}, err
	}
	key, packets := flow.key, flow.packets
	r := udpReport{Flow: fmt.Sprintf("%s:%d -> %s:%d", key.src, key.sport, key.dst, key.dport), Packets: len(packets), PayloadBytes: flow.bytes, writeDiagnostic: writeDiagnostic}
	r.diagnostic("decode_transport", "started", "", map[string]int{"udp_packets": len(packets)})
	if r.diagnosticErr != nil {
		return r, r.diagnosticErr
	}
	if len(packets) == 0 {
		r.diagnostic("decode_transport", "incomplete", "no_udp_flow", nil)
		return r, r.diagnosticErr
	}
	r.LargestPacket, r.PeakBurstBytes, r.PeakAtSeconds = measureUDPFlow(packets)
	completed, inventoryGUIDs, dumpDir, err := assembleUnrealMessages(ctx, &r, packets, dumpDir)
	if err != nil {
		return r, err
	}
	r.diagnostic("decode_transport", "complete", "", map[string]int{
		"unreal_packets": r.UnrealPackets, "unreal_bunches": r.UnrealBunches,
		"partial_bunches": r.PartialBunches, "completed_messages": len(completed),
	})
	if err := inspectCompletedMessages(ctx, &r, completed, inventoryGUIDs, dumpDir); err != nil {
		return r, err
	}
	r.diagnostic("decode_structure", "complete", "", r.structureCounts())
	if err := decodeDomains(ctx, &r, packets, completed, catalogPath, characterCatalogPath, forkCatalogPath, resourceCatalogPath, probeCharacters); err != nil {
		return r, err
	}
	return r, errors.Join(ctx.Err(), r.diagnosticErr)
}
