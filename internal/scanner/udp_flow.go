package scanner

import (
	"cmp"
	"context"
	"encoding/binary"
	"net"
	"slices"

	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

// Match the transports consumed below and by the TCP frame decoder. This
// predicate filters memory use after capture; it does not change network traffic.
func scannerPacket(data []byte) bool {
	if len(data) < 42 || binary.BigEndian.Uint16(data[12:14]) != 0x0800 {
		return false
	}
	offset := 14 + int(data[14]&15)*4
	if offset < 34 || offset+8 > len(data) {
		return false
	}
	if data[23] == 17 {
		return true
	}
	return data[23] == 6 && (binary.BigEndian.Uint16(data[offset:offset+2]) == 30031 || binary.BigEndian.Uint16(data[offset+2:offset+4]) == 30031)
}

type flowKey struct {
	src   string
	sport uint16
	dst   string
	dport uint16
}

type timedUDPPacket struct {
	ts   float64
	data []byte
}

const maxUDPRecoveryAttempts = 5

type udpFlow struct {
	key     flowKey
	packets []timedUDPPacket
	bytes   int
}

type udpFilterCounts struct {
	admitted, portExcluded, privateEndpoints, malformed int
}

func (c udpFilterCounts) counts() map[string]int {
	return map[string]int{
		"udp_admitted":          c.admitted,
		"udp_port_excluded":     c.portExcluded,
		"udp_private_endpoints": c.privateEndpoints,
		"udp_malformed":         c.malformed,
	}
}

func collectUDPFlows(packets []packet, port uint16, counts *udpFilterCounts) map[flowKey]udpFlow {
	if counts == nil {
		counts = &udpFilterCounts{}
	}
	flows := map[flowKey]udpFlow{}
	for _, packet := range packets {
		data := packet.data
		if len(data) < 24 || binary.BigEndian.Uint16(data[12:14]) != 0x0800 || data[23] != 17 {
			continue
		}
		ipOffset := 14
		headerLength := int(data[ipOffset]&15) * 4
		if headerLength < 20 || len(data) < ipOffset+headerLength+8 {
			counts.malformed++
			continue
		}
		udpOffset := ipOffset + headerLength
		sourcePort := binary.BigEndian.Uint16(data[udpOffset : udpOffset+2])
		destinationPort := binary.BigEndian.Uint16(data[udpOffset+2 : udpOffset+4])
		if port != 0 && sourcePort != port && destinationPort != port {
			counts.portExcluded++
			continue
		}
		if port == 0 && (sourcePort == 53 || destinationPort == 53 || sourcePort == 443 || destinationPort == 443 || sourcePort == 5353 || destinationPort == 5353) {
			counts.portExcluded++
			continue
		}
		end := udpOffset + int(binary.BigEndian.Uint16(data[udpOffset+4:udpOffset+6]))
		if end > len(data) {
			end = len(data)
		}
		if udpOffset+8 > end {
			counts.malformed++
			continue
		}
		key := flowKey{
			src:   net.IP(data[ipOffset+12 : ipOffset+16]).String(),
			sport: sourcePort,
			dst:   net.IP(data[ipOffset+16 : ipOffset+20]).String(),
			dport: destinationPort,
		}
		if isPrivateIPv4(key.src) && isPrivateIPv4(key.dst) {
			counts.privateEndpoints++
			continue
		}
		payload := append([]byte(nil), data[udpOffset+8:end]...)
		flow := flows[key]
		flow.key = key
		flow.bytes += len(payload)
		flow.packets = append(flow.packets, timedUDPPacket{ts: packet.ts, data: payload})
		flows[key] = flow
		counts.admitted++
	}
	return flows
}

func compareUDPFlows(a, b udpFlow) int {
	return cmp.Or(cmp.Compare(b.bytes, a.bytes),
		cmp.Compare(a.key.src, b.key.src), cmp.Compare(a.key.sport, b.key.sport),
		cmp.Compare(a.key.dst, b.key.dst), cmp.Compare(a.key.dport, b.key.dport))
}

func selectPrimaryUDPFlow(flows map[flowKey]udpFlow) udpFlow {
	var best udpFlow
	for _, flow := range flows {
		if flow.bytes > 0 && compareUDPFlows(flow, best) < 0 {
			best = flow
		}
	}
	return best
}

// Unreal parsing ranks recovery candidates. A parser match alone does not
// establish that a flow contains account data.
func rankUDPRecoveryFlows(ctx context.Context, flows map[flowKey]udpFlow, primary flowKey) ([]udpFlow, int, error) {
	type scoredFlow struct {
		flow   udpFlow
		unreal int
	}
	var scored []scoredFlow
	for key, flow := range flows {
		if key == primary || flow.bytes == 0 {
			continue
		}
		unreal := 0
		for _, packet := range flow.packets {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			if _, ok := scannerunreal.ParsePacket(packet.data); ok {
				unreal++
			}
		}
		if unreal > 0 {
			scored = append(scored, scoredFlow{flow: flow, unreal: unreal})
		}
	}
	slices.SortFunc(scored, func(a, b scoredFlow) int {
		return cmp.Or(cmp.Compare(b.unreal, a.unreal), compareUDPFlows(a.flow, b.flow))
	})
	eligible := len(scored)
	scored = scored[:min(eligible, maxUDPRecoveryAttempts)]
	candidates := make([]udpFlow, 0, len(scored))
	for _, candidate := range scored {
		candidates = append(candidates, candidate.flow)
	}
	return candidates, eligible, nil
}

func measureUDPFlow(packets []timedUDPPacket) (largest, peakBytes int, peakAt float64) {
	if len(packets) == 0 {
		return 0, 0, 0
	}
	base := packets[0].ts
	for index, packet := range packets {
		largest = max(largest, len(packet.data))
		burst := 0
		for next := index; next < len(packets) && packets[next].ts-packet.ts <= .1; next++ {
			burst += len(packets[next].data)
		}
		if burst > peakBytes {
			peakBytes = burst
			peakAt = packet.ts - base
		}
	}
	return largest, peakBytes, peakAt
}
