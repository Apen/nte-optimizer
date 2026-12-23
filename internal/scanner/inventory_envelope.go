package scanner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

const maxDecodedInventoryBytes = 256 << 20

// Some login inventory RPCs on channel 3 carry a byte-array envelope instead
// of directly serialized records. A single message can contain several RPCs.
func decodeInventoryEnvelopes(ctx context.Context, completed []completedMessage) ([]invStream, error) {
	var streams []invStream
	seen := make(map[[32]byte]bool)
	total := 0
	for _, message := range completed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if message.channel != 3 {
			continue
		}
		start := 0
		if message.exports {
			_, start = scannerunreal.ParsePackageExportsAt(message.data, message.bits)
		}
		for _, block := range scannerunreal.ParseContentBlocks(message.data, message.bits, start) {
			envelope, ok := readInventoryEnvelope(block)
			if !ok {
				continue
			}
			hash := sha256.Sum256(envelope)
			if seen[hash] {
				continue
			}
			seen[hash] = true
			stream, ok := unpackInventoryEnvelope(envelope)
			if !ok {
				continue
			}
			if len(stream.data) > maxDecodedInventoryBytes-total {
				return nil, fmt.Errorf("decoded inventory exceeds %d bytes", maxDecodedInventoryBytes)
			}
			total += len(stream.data)
			streams = append(streams, stream)
		}
	}
	return streams, ctx.Err()
}

func readInventoryEnvelope(block scannerunreal.ContentBlock) ([]byte, bool) {
	if !block.Actor || block.HasReplication {
		return nil, false
	}
	r := invBits{data: block.Data, bitLen: block.Bits}
	field, ok := r.bits(8)
	if !ok || field != 0x88 {
		return nil, false
	}
	bits, ok := r.packed()
	if !ok || int(bits) != r.bitLen-r.cursor {
		return nil, false
	}
	// The observed RPC has 34 bits before the 16-bit byte-array length and
	// a 105-bit suffix after its payload. The RPC's meaning is not inferred.
	if _, ok := r.bits(34); !ok {
		return nil, false
	}
	size, ok := r.u16()
	if !ok || int(size)*8 != r.bitLen-r.cursor-105 {
		return nil, false
	}
	return r.bytes(int(size))
}

func unpackInventoryEnvelope(envelope []byte) (invStream, bool) {
	if len(envelope) < 10 || envelope[0] != 3 {
		return invStream{}, false
	}
	bits := uint64(binary.LittleEndian.Uint32(envelope[2:6]))
	size := (bits + 7) / 8
	if size == 0 || size > maxReassembledMessageBytes {
		return invStream{}, false
	}
	data := envelope[10:]
	switch envelope[1] {
	case 0:
		if len(data) != int(size) {
			return invStream{}, false
		}
	case 1:
		// Compressed envelopes end with a zero byte outside the LZ4 block.
		// The decoded block repeats its first four bytes after the declared data.
		if len(data) < 2 || data[len(data)-1] != 0 || size < 4 {
			return invStream{}, false
		}
		decoded, ok := scannerunreal.DecodeLZ4BlockLimited(data[:len(data)-1], int(size)+4)
		if !ok || len(decoded) != int(size)+4 || !bytes.Equal(decoded[:4], decoded[size:]) {
			return invStream{}, false
		}
		data = decoded[:size]
	default:
		return invStream{}, false
	}
	return invStream{data: data, bits: int(bits)}, true
}
