package scanner

import (
	"bytes"
	"testing"
)

func TestInventoryBitReadsAtEveryAlignment(t *testing.T) {
	data := []byte{0xab, 0x41, 0x70, 0x05, 0xee, 0x94, 0xd8, 0x19, 0x56, 0x80}
	for start := 0; start <= len(data)*8; start++ {
		for width := 0; width <= len(data)*8-start; width++ {
			want := make([]byte, (width+7)/8)
			var value uint64
			for i := 0; i < width; i++ {
				bit := data[(start+i)/8] >> ((start + i) % 8) & 1
				want[i/8] |= bit << (i % 8)
				value |= uint64(bit) << i
			}
			extracted, ok := extractBitRange(data, start, width)
			if !ok || !bytes.Equal(extracted, want) {
				t.Fatalf("range at %d with width %d: got %x, want %x", start, width, extracted, want)
			}
			if width <= 64 {
				reader := invBits{data: data, bitLen: start + width, cursor: start}
				got, ok := reader.bits(width)
				if !ok || got != value || reader.cursor != start+width {
					t.Fatalf("read at %d with width %d: got %#x, want %#x", start, width, got, value)
				}
				if _, ok := reader.bits(1); ok {
					t.Fatalf("read past the declared bit length at %d", reader.cursor)
				}
			}
		}
	}
}
