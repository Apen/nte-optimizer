package scanner

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

func fixtureInventoryEnvelope(data []byte, bits int, compressed bool) []byte {
	envelope := make([]byte, 10)
	envelope[0] = 3
	binary.LittleEndian.PutUint32(envelope[2:6], uint32(bits))
	if !compressed {
		return append(envelope, data...)
	}
	envelope[1] = 1
	// A literal-only LZ4 sequence is sufficient for a sanitized fixture.
	// The protocol appends a copy of the first four bytes before compression.
	decoded := append(bytes.Clone(data), data[:4]...)
	if len(decoded) < 15 {
		envelope = append(envelope, byte(len(decoded)<<4))
	} else {
		envelope = append(envelope, 0xf0)
		left := len(decoded) - 15
		for left >= 255 {
			envelope = append(envelope, 255)
			left -= 255
		}
		envelope = append(envelope, byte(left))
	}
	envelope = append(envelope, decoded...)
	return append(envelope, 0)
}

func fixtureInventoryRPC(envelope []byte) recordWriter {
	var inner, block, message recordWriter
	inner.put(0, 34)
	inner.put(uint64(len(envelope)), 16)
	for _, value := range envelope {
		inner.put(uint64(value), 8)
	}
	inner.put(0, 64)
	inner.put(0, 41) // 105-bit suffix
	block.put(0x88, 8)
	fixturePacked(&block, uint32(inner.bits))
	block.data, block.bits = scannerunreal.AppendBits(block.data, block.bits, inner.data, inner.bits)
	message.put(2, 2) // actor content block without replication
	fixturePacked(&message, uint32(block.bits))
	message.data, message.bits = scannerunreal.AppendBits(message.data, message.bits, block.data, block.bits)
	return message
}

func TestDecodeInventoryEnvelopesHandlesMultipleBlocksAndRetransmissions(t *testing.T) {
	first := []byte{1, 0, 4, 0, 56, 20, 32, 1}
	second := []byte{2, 0, 6, 0, 2, 3, 5, 0}
	compressed := fixtureInventoryRPC(fixtureInventoryEnvelope(first, 63, true))
	plain := fixtureInventoryRPC(fixtureInventoryEnvelope(second, 64, false))
	data, bits := scannerunreal.AppendBits(bytes.Clone(compressed.data), compressed.bits, plain.data, plain.bits)
	message := completedMessage{data: data, bits: bits, channel: 3}
	streams, err := decodeInventoryEnvelopes(t.Context(), []completedMessage{message, message, {data: data, bits: bits, channel: 4}})
	if err != nil || len(streams) != 2 {
		t.Fatalf("streams=%d, error=%v", len(streams), err)
	}
	if !bytes.Equal(streams[0].data, first) || streams[0].bits != 63 || !bytes.Equal(streams[1].data, second) || streams[1].bits != 64 {
		t.Fatal("decoded payload or bit lengths differ")
	}
}

func TestInventoryEnvelopeRejectsInvalidLengthsAndCompression(t *testing.T) {
	data := []byte{1, 0, 4, 0, 5, 6, 7, 8}
	for _, tc := range []struct {
		name       string
		compressed bool
		mutate     func([]byte) []byte
	}{
		{"unknown version", false, func(b []byte) []byte { b[0] = 4; return b }},
		{"unknown compression", false, func(b []byte) []byte { b[1] = 2; return b }},
		{"truncated plain payload", false, func(b []byte) []byte { return b[:len(b)-1] }},
		{"oversized declaration", true, func(b []byte) []byte { binary.LittleEndian.PutUint32(b[2:6], ^uint32(0)); return b }},
		{"invalid LZ4", true, func(b []byte) []byte { b[10] = 0xff; return b }},
		{"invalid repeated prefix", true, func(b []byte) []byte { b[len(b)-2] ^= 1; return b }},
		{"missing zero suffix", true, func(b []byte) []byte { b[len(b)-1] = 1; return b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope := tc.mutate(fixtureInventoryEnvelope(data, 64, tc.compressed))
			if _, ok := unpackInventoryEnvelope(envelope); ok {
				t.Fatal("malformed envelope accepted")
			}
		})
	}
	rpc := fixtureInventoryRPC(fixtureInventoryEnvelope(data, 64, true))
	streams, err := decodeInventoryEnvelopes(t.Context(), []completedMessage{{data: rpc.data, bits: rpc.bits - 1, channel: 3}})
	if err != nil || len(streams) != 0 {
		t.Fatalf("truncated RPC accepted, streams=%d error=%v", len(streams), err)
	}
}

func TestCompressedInventoryReachesEveryDomainDecoder(t *testing.T) {
	writeCatalog := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name+".json")
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	equipment := writeCatalog("equipment", `{"items":{"cell_test":{"kind":"module"}}}`)
	characters := writeCatalog("characters", `{"characters":{"1003":{"codename":"Test"}}}`)
	arcs := writeCatalog("arcs", `{"forks":{"fork_test":{"max_star":1}}}`)
	resources := writeCatalog("resources", `{"items":{"resource_test":{}}}`)
	var body []byte
	for _, packet := range syntheticAccountPackets(t)[1:] {
		body = append(body, packet.data[42:]...)
	}
	var resource recordWriter
	resource.putString("resource_test")
	resource.putNetID(itemNetID{Solt: 1, Serial: 4})
	resource.put(17, 64)
	resource.put(0, 32)
	resource.put(500, 64)
	body = append(body, resource.data...)
	rpc := fixtureInventoryRPC(fixtureInventoryEnvelope(body, len(body)*8, true))
	packet := fixtureUnrealBunch(scannerunreal.Bunch{Channel: 3, Reliable: true, Sequence: 1, Data: rpc.data, DataBits: rpc.bits}, true, true)
	flow := udpFlow{packets: []timedUDPPacket{{data: packet}}, bytes: len(packet)}
	result, err := analyzeUDPFlow(t.Context(), flow, "", equipment, characters, arcs, resources, false, nil)
	if err != nil || !result.hasRequiredAccountData() || result.DecodedItems != 1 || len(result.Characters) != 1 || len(result.Weapons) != 1 || len(result.Resources) != 1 || result.Resources[0].Quantity != 17 {
		t.Fatalf("compressed account decoded items=%d chars=%d arcs=%d resources=%d, error=%v", result.DecodedItems, len(result.Characters), len(result.Weapons), len(result.Resources), err)
	}
	// A literal-only test block can also expose some record bytes in the raw
	// packet. Verify that every domain works with only the reconstructed RPC.
	result = udpReport{}
	err = decodeDomains(t.Context(), &result, nil, []completedMessage{{data: rpc.data, bits: rpc.bits, channel: 3}}, equipment, characters, arcs, resources, false)
	if err != nil || !result.hasRequiredAccountData() || result.DecodedItems != 1 || len(result.Characters) != 1 || len(result.Weapons) != 1 || len(result.Resources) != 1 {
		t.Fatalf("reconstructed account decoded items=%d chars=%d arcs=%d resources=%d, error=%v", result.DecodedItems, len(result.Characters), len(result.Weapons), len(result.Resources), err)
	}
}
