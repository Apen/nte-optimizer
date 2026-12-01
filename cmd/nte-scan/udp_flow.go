package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"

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

const maxUDPFlowCandidates = 5

type udpFlow struct {
	key     flowKey
	packets []timedUDPPacket
	bytes   int
}

func rankedUDPFlows(packets []packet, port uint16) []udpFlow {
	flows := map[flowKey][]timedUDPPacket{}
	for _, packet := range packets {
		data := packet.data
		if len(data) < 42 || binary.BigEndian.Uint16(data[12:14]) != 0x0800 {
			continue
		}
		ipOffset := 14
		headerLength := int(data[ipOffset]&15) * 4
		if headerLength < 20 || len(data) < ipOffset+headerLength+8 || data[ipOffset+9] != 17 {
			continue
		}
		udpOffset := ipOffset + headerLength
		sourcePort := binary.BigEndian.Uint16(data[udpOffset : udpOffset+2])
		destinationPort := binary.BigEndian.Uint16(data[udpOffset+2 : udpOffset+4])
		if port != 0 && sourcePort != port && destinationPort != port {
			continue
		}
		if port == 0 && (sourcePort == 53 || destinationPort == 53 || sourcePort == 443 || destinationPort == 443 || sourcePort == 5353 || destinationPort == 5353) {
			continue
		}
		end := udpOffset + int(binary.BigEndian.Uint16(data[udpOffset+4:udpOffset+6]))
		if end > len(data) {
			end = len(data)
		}
		if udpOffset+8 > end {
			continue
		}
		key := flowKey{
			src:   net.IP(data[ipOffset+12 : ipOffset+16]).String(),
			sport: sourcePort,
			dst:   net.IP(data[ipOffset+16 : ipOffset+20]).String(),
			dport: destinationPort,
		}
		if isPrivateIPv4(key.src) && isPrivateIPv4(key.dst) {
			continue
		}
		flows[key] = append(flows[key], timedUDPPacket{ts: packet.ts, data: append([]byte(nil), data[udpOffset+8:end]...)})
	}
	candidates := make([]udpFlow, 0, len(flows))
	for key, flow := range flows {
		payloadBytes := 0
		for _, packet := range flow {
			payloadBytes += len(packet.data)
		}
		candidates = append(candidates, udpFlow{key: key, packets: flow, bytes: payloadBytes})
	}
	// Order by size, then by key, so ties are deterministic.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].bytes != candidates[j].bytes {
			return candidates[i].bytes > candidates[j].bytes
		}
		return fmt.Sprint(candidates[i].key) < fmt.Sprint(candidates[j].key)
	})
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) > maxUDPFlowCandidates {
		candidates = candidates[:maxUDPFlowCandidates]
	}
	return candidates
}

// selectPrimaryUDPFlow returns the flow carrying the most Unreal game packets
// among the largest candidates. Size alone is unreliable: tunnels, voice or
// streaming traffic can exceed the game flow. Without any Unreal packet the
// largest flow is returned.
func selectPrimaryUDPFlow(packets []packet, port uint16) (flowKey, []timedUDPPacket, int) {
	candidates := rankedUDPFlows(packets, port)
	if len(candidates) == 0 {
		return flowKey{}, nil, 0
	}
	best, bestUnreal := candidates[0], -1
	for _, candidate := range candidates {
		unreal := 0
		for _, packet := range candidate.packets {
			if _, ok := scannerunreal.ParsePacket(packet.data); ok {
				unreal++
			}
		}
		if unreal > bestUnreal {
			best, bestUnreal = candidate, unreal
		}
	}
	return best.key, best.packets, best.bytes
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
