package scanner

import (
	"bytes"
	"context"
	"testing"

	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

func fixtureUnrealBunch(bunch scannerunreal.Bunch, info, extended bool) []byte {
	var w recordWriter
	w.put(0, 6) // packet type and handshake
	w.put(0, 32)
	w.put(0, 32) // one acknowledgement word
	w.bit(boolBit(info))
	if info {
		w.put(0, 10)
		w.put(1, 1)
		if extended {
			w.put(49, 8)
		}
	}
	w.put(0, 2) // no control or pause flags
	w.bit(boolBit(bunch.Reliable))
	fixturePacked(&w, bunch.Channel)
	w.bit(boolBit(bunch.Exports))
	w.put(0, 1)
	w.bit(boolBit(bunch.Partial))
	if bunch.Reliable {
		w.put(uint64(bunch.Sequence), 10)
	}
	if bunch.Partial {
		w.bit(boolBit(bunch.Initial))
		w.put(0, 1)
		w.bit(boolBit(bunch.Final))
	}
	if bunch.Reliable {
		w.put(1, 1)
		fixturePacked(&w, 1)
	}
	w.put(uint64(bunch.DataBits), 13)
	w.data, w.bits = scannerunreal.AppendBits(w.data, w.bits, bunch.Data, bunch.DataBits)
	w.put(0, 1) // observed trailing bit
	w.put(1, 1) // packet termination
	return w.data
}

func boolBit(value bool) uint64 {
	if value {
		return 1
	}
	return 0
}

func TestPacketInfoLayoutsPreserveBunches(t *testing.T) {
	bunch := scannerunreal.Bunch{Channel: 3, Reliable: true, Sequence: 127, Data: []byte("synthetic bunch"), DataBits: 120}
	for _, tc := range []struct {
		name           string
		info, extended bool
	}{
		{"without info", false, false},
		{"legacy info", true, false},
		{"extended server info", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packet := fixtureUnrealBunch(bunch, tc.info, tc.extended)
			got, ok := scannerunreal.ParsePacketWithInfoLayout(packet, tc.extended)
			if !ok || len(got) != 1 || got[0].Channel != bunch.Channel || got[0].Sequence != bunch.Sequence ||
				!bytes.Equal(got[0].Data, bunch.Data) || got[0].DataBits != bunch.DataBits || !got[0].Reliable {
				t.Fatalf("packet layout produced %d bunches, parsed=%v", len(got), ok)
			}
			report := udpReport{}
			completed, _, _, err := assembleUnrealMessages(t.Context(), &report, []timedUDPPacket{{data: packet}}, "")
			if err != nil || len(completed) != 1 || !bytes.Equal(completed[0].data, bunch.Data) {
				t.Fatalf("flow decoding produced %d messages, error=%v", len(completed), err)
			}
		})
	}
}

func TestAssembleUnrealMessagesIgnoresReliableRetransmissions(t *testing.T) {
	var packets []timedUDPPacket
	for index, payload := range [][]byte{[]byte("first"), []byte("middle"), []byte("last")} {
		bunch := scannerunreal.Bunch{Channel: 3, Reliable: true, Sequence: uint16(1022+index) & 1023,
			Partial: true, Initial: index == 0, Final: index == 2, Data: payload, DataBits: len(payload) * 8}
		data := fixtureUnrealBunch(bunch, true, true)
		packets = append(packets, timedUDPPacket{data: data}, timedUDPPacket{data: data})
	}
	report := udpReport{}
	completed, _, _, err := assembleUnrealMessages(t.Context(), &report, packets, "")
	if err != nil || len(completed) != 1 || string(completed[0].data) != "firstmiddlelast" {
		t.Fatalf("reassembly produced %d messages, error=%v", len(completed), err)
	}
	if report.PartialBunches != 6 || report.Assemblies != 1 {
		t.Fatalf("unexpected fragment/assembly counts: %d/%d", report.PartialBunches, report.Assemblies)
	}
}

func TestReliableFragmentSequenceCanWrap(t *testing.T) {
	var channel reliableChannel
	first := scannerunreal.Bunch{Reliable: true, Partial: true, Initial: true, Data: []byte{1}, DataBits: 8}
	if channel.duplicateFragment(first) || !channel.duplicateFragment(first) {
		t.Fatal("first reliable fragment was not deduplicated correctly")
	}
	for sequence := 1; sequence < 1024; sequence++ {
		channel.duplicateFragment(scannerunreal.Bunch{Reliable: true, Sequence: uint16(sequence)})
	}
	if channel.duplicateFragment(first) {
		t.Fatal("new fragment was discarded after sequence wrap")
	}
}

func TestAssembleUnrealMessagesCollectsReadablePayloadWithoutBunches(t *testing.T) {
	report := udpReport{}
	completed, inventoryGUIDs, dumpDir, err := assembleUnrealMessages(context.Background(), &report, []timedUDPPacket{{data: []byte("readable_payload")}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(completed) != 0 || len(inventoryGUIDs) != 0 || dumpDir != "" {
		t.Fatalf("unexpected assembly result: completed=%d guids=%d dump=%q", len(completed), len(inventoryGUIDs), dumpDir)
	}
	if len(report.Readable) != 1 || report.Readable[0] != "readable_payload" {
		t.Fatalf("readable strings = %#v", report.Readable)
	}
}

func TestInspectCompletedMessagesHandlesEmptyInput(t *testing.T) {
	report := udpReport{}
	inspectCompletedMessages(context.Background(), &report, nil, nil, "")
	if report.InventoryPayloads != 0 || report.RPC256 != 0 || len(report.InventoryProperties) != 0 {
		t.Fatalf("empty inspection changed report: %#v", report)
	}
}
