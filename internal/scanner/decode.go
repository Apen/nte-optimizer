package scanner

import (
	"bytes"
	"net"
	"sort"
	"strings"

	scannerpcap "nte-optimizer/internal/scanner/pcap"
	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

type packet struct {
	ts   float64
	data []byte
}

func decodeTCP(r *report, unique []packet) error {
	key, segs := scannerpcap.LargestInboundTCPFlow(toScannerPackets(unique), 30031)
	var frames [][]byte
	var err error
	if len(segs) > 0 {
		stream, reErr := scannerpcap.Reassemble(segs)
		if reErr != nil {
			return reErr
		}
		r.TCPFlow = key.String()
		r.TCPSegments = len(segs)
		r.TCPReassembledBytes = len(stream)
		frames, err = scannerunreal.ExtractFrames(stream)
		if err != nil {
			return err
		}
	}
	r.Frames = len(frames)
	for i, raw := range frames {
		decoded, ok := scannerunreal.DecodeLZ4Block(raw)
		if !ok {
			continue
		}
		markers := interestingMarkers(decoded)
		records := recordNames(decoded)
		r.Blocks = append(r.Blocks, blockReport{Frame: i, CompressedBytes: len(raw), DecodedBytes: len(decoded), Markers: markers, Records: records})
		r.LZ4BlocksDecoded++
		if len(decoded) > r.LargestDecodedBlock {
			r.LargestDecodedBlock = len(decoded)
		}
	}
	return nil
}

func recordNames(b []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range asciiStrings(b, 6) {
		if len(s) > 80 || (!strings.HasSuffix(s, "Record") && !strings.HasSuffix(s, "Rec")) {
			continue
		}
		valid := true
		for _, c := range s {
			if !(c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
				valid = false
				break
			}
		}
		if valid && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func isPrivateIPv4(s string) bool {
	ip := net.ParseIP(s).To4()
	if ip == nil {
		return true
	}
	return ip[0] == 10 || ip[0] == 127 || (ip[0] == 192 && ip[1] == 168) || (ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) || (ip[0] == 169 && ip[1] == 254) || ip[0] >= 224
}

func asciiStrings(b []byte, min int) []string {
	var out []string
	for i := 0; i < len(b); {
		if b[i] < 32 || b[i] > 126 {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] >= 32 && b[j] <= 126 {
			j++
		}
		if j-i >= min {
			s := string(b[i:j])
			if strings.IndexFunc(s, func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }) >= 0 {
				out = append(out, s)
			}
		}
		i = j
	}
	return out
}

func readSelectedPCAPNG(path string) ([]packet, scannerpcap.SelectionSummary, error) {
	packets, summary, err := scannerpcap.ReadFileSelected(path, scannerPacket)
	if err != nil {
		return nil, summary, err
	}
	out := make([]packet, len(packets))
	for index, capturedPacket := range packets {
		out[index] = packet{ts: capturedPacket.Timestamp, data: capturedPacket.Data}
	}
	return out, summary, nil
}

func dedupe(in []packet) []packet {
	unique := scannerpcap.Deduplicate(toScannerPackets(in), .002)
	out := make([]packet, len(unique))
	for index, capturedPacket := range unique {
		out[index] = packet{ts: capturedPacket.Timestamp, data: capturedPacket.Data}
	}
	return out
}

func toScannerPackets(in []packet) []scannerpcap.Packet {
	packets := make([]scannerpcap.Packet, len(in))
	for index, capturedPacket := range in {
		packets[index] = scannerpcap.Packet{Timestamp: capturedPacket.ts, Data: capturedPacket.data}
	}
	return packets
}

func interestingMarkers(b []byte) []string {
	names := []string{"AchievementRecord", "TraceItemDataRec", "LockerRecord", "SystematicPlayerRecord", "GashaponHistoryRecord", "StoreBrandItemRecord", "RandomItemFixedRecord", "RandomItemDynamicRecord"}
	var found []string
	for _, n := range names {
		if bytes.Contains(b, append([]byte(n), 0)) {
			found = append(found, n)
		}
	}
	return found
}
