package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"nte-optimizer/internal/scanlog"
	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

func TestReadSelectedPCAPNGFindsWiFiUDPFlow(t *testing.T) {
	payload := []byte("synthetic Wi-Fi payload")
	ethernet := udpFrame(t, "192.168.0.2", "198.51.100.1", 51000, 30031, payload)
	binary.BigEndian.PutUint16(ethernet[16:18], uint16(len(ethernet)-14))
	wifi := make([]byte, 26)
	wifi[0], wifi[1] = 0x88, 0x02
	wifi = append(wifi, 0xaa, 0xaa, 0x03, 0, 0, 0, 0x08, 0)
	wifi = append(wifi, ethernet[14:]...)

	path := writeUDPTestCapture(t, [][]byte{wifi})
	packets, summary, err := readSelectedPCAPNG(path)
	if err != nil {
		t.Fatal(err)
	}
	flow := selectPrimaryUDPFlow(collectUDPFlows(packets, 30031, nil))
	if summary.SourcePackets != 1 || summary.SelectedPackets != 1 || flow.key.dport != 30031 ||
		len(flow.packets) != 1 || !bytes.Equal(flow.packets[0].data, payload) {
		t.Fatalf("expected Wi-Fi UDP flow, got selection %+v, port %d and %d UDP packets", summary, flow.key.dport, len(flow.packets))
	}
}

func writeUDPTestCapture(t *testing.T, frames [][]byte) string {
	t.Helper()
	block := func(kind uint32, body []byte) []byte {
		size := uint32(12 + ((len(body) + 3) &^ 3))
		data := make([]byte, size)
		binary.LittleEndian.PutUint32(data, kind)
		binary.LittleEndian.PutUint32(data[4:], size)
		copy(data[8:], body)
		binary.LittleEndian.PutUint32(data[size-4:], size)
		return data
	}
	section := block(0x0a0d0d0a, []byte{0x4d, 0x3c, 0x2b, 0x1a, 1, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255})
	intf := block(1, []byte{1, 0, 0, 0, 255, 255, 0, 0}) // Ethernet link type.
	capture := append(section, intf...)
	for index, frame := range frames {
		header := make([]byte, 20)
		binary.LittleEndian.PutUint32(header[8:12], uint32(index)*1_000_000)
		binary.LittleEndian.PutUint32(header[12:], uint32(len(frame)))
		binary.LittleEndian.PutUint32(header[16:], uint32(len(frame)))
		capture = append(capture, block(6, append(header, frame...))...)
	}
	path := filepath.Join(t.TempDir(), "synthetic.pcapng")
	if err := os.WriteFile(path, capture, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUDPFilterCountsExclusiveReasons(t *testing.T) {
	makeFrame := func(destination string, port uint16) []byte {
		return udpFrame(t, "192.168.0.2", destination, 51000, port, []byte("payload"))
	}
	badLength := makeFrame("198.51.100.1", 30031)
	binary.BigEndian.PutUint16(badLength[38:40], 7)
	packets := []packet{
		{data: makeFrame("198.51.100.1", 30031)},
		{data: makeFrame("192.168.0.3", 443)},
		{data: makeFrame("192.168.0.3", 30031)},
		{data: badLength},
	}
	var counts udpFilterCounts
	flows := collectUDPFlows(packets, 0, &counts)
	if len(flows) != 1 || counts != (udpFilterCounts{admitted: 1, portExcluded: 1, privateEndpoints: 1, malformed: 1}) {
		t.Fatalf("unexpected UDP filtering: %d flows, %+v", len(flows), counts)
	}
}

func TestSelectPrimaryUDPFlowFiltersNoiseAndChoosesLargest(t *testing.T) {
	packets := []packet{
		{ts: 1, data: udpFrame(t, "10.0.0.2", "8.8.8.8", 51000, 53, []byte("ignored dns"))},
		{ts: 2, data: udpFrame(t, "10.0.0.2", "20.1.1.1", 51000, 30031, []byte("small"))},
		{ts: 3, data: udpFrame(t, "10.0.0.2", "20.1.1.2", 51001, 30032, []byte("largest payload"))},
	}
	flow := selectPrimaryUDPFlow(collectUDPFlows(packets, 0, nil))
	if flow.key.dport != 30032 || len(flow.packets) != 1 || flow.bytes != len("largest payload") {
		t.Fatalf("unexpected selected flow: %#v, packets=%d bytes=%d", flow.key, len(flow.packets), flow.bytes)
	}
}

func syntheticUnrealPayload() []byte {
	// Zero bits parse as empty Unreal bunches; the final set bit terminates the packet.
	unreal := make([]byte, 16)
	unreal[15] = 0x80
	return unreal
}

func TestRecoverUDPFlowFindsGameBehindLargerNoise(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		noiseFlows int
	}{
		{"larger flow", 1},
		{"game ranks sixth by size", 5},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			packets := []packet{{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, syntheticUnrealPayload())}}
			for index := range scenario.noiseFlows {
				noise := bytes.Repeat([]byte{0xff}, 400+index)
				packets = append(packets, packet{data: udpFrame(t, "10.0.0.2", "104.0.0.1", 51000, 19318+uint16(index), noise)})
			}
			flows := collectUDPFlows(packets, 0, nil)
			primary := selectPrimaryUDPFlow(flows)
			if primary.key.dport == 30140 {
				t.Fatal("expected a larger flow to be tried first")
			}
			attempts := 0
			selected, result, err := recoverUDPFlow(t.Context(), flows, primary, udpReport{}, func(flow udpFlow, _ func(scanlog.Event) error) (udpReport, error) {
				attempts++
				if flow.key.dport != 30140 {
					t.Fatalf("tried noise flow %d", flow.key.dport)
				}
				return completeUDPTestReport(), nil
			})
			if err != nil || attempts != 1 || selected.key.dport != 30140 || !result.hasRequiredAccountData() {
				t.Fatalf("selected port %d after %d attempts, complete=%v, error=%v", selected.key.dport, attempts, result.hasRequiredAccountData(), err)
			}
		})
	}
}

func TestRecoverUDPFlowRequiresAccountDataAfterParseMatches(t *testing.T) {
	game := make([]byte, 1200)
	copy(game, syntheticUnrealPayload())
	packets := []packet{{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, game)}}
	for _, payload := range syntheticUnrealFalsePositives(t) {
		packets = append(packets, packet{data: udpFrame(t, "10.0.0.2", "104.0.0.1", 51000, 19318, payload)})
	}
	flows := collectUDPFlows(packets, 0, nil)
	primary := selectPrimaryUDPFlow(flows)
	if primary.key.dport != 30140 {
		t.Fatalf("initial port = %d, want game", primary.key.dport)
	}

	t.Run("complete primary is preserved", func(t *testing.T) {
		selected, result, err := recoverUDPFlow(t.Context(), flows, primary, completeUDPTestReport(), func(udpFlow, func(scanlog.Event) error) (udpReport, error) {
			t.Fatal("a complete decode must not try another flow")
			return udpReport{}, nil
		})
		if err != nil || selected.key != primary.key || !result.hasRequiredAccountData() {
			t.Fatalf("selected port %d, complete=%v, error=%v", selected.key.dport, result.hasRequiredAccountData(), err)
		}
	})

	t.Run("false positives are rejected before the next candidate", func(t *testing.T) {
		noisy := packet{data: udpFrame(t, "10.0.0.2", "104.0.0.1", 51000, 19319, bytes.Repeat([]byte{0xff}, 1400))}
		flows := collectUDPFlows(append(packets, noisy), 0, nil)
		primary := selectPrimaryUDPFlow(flows)
		var tried []uint16
		selected, result, err := recoverUDPFlow(t.Context(), flows, primary, udpReport{}, func(flow udpFlow, _ func(scanlog.Event) error) (udpReport, error) {
			tried = append(tried, flow.key.dport)
			if flow.key.dport == 30140 {
				return completeUDPTestReport(), nil
			}
			return udpReport{DecodedItems: 1, Characters: []characterItem{{}}}, nil
		})
		if err != nil || len(tried) != 2 || tried[0] != 19318 || tried[1] != 30140 || selected.key.dport != 30140 || !result.hasRequiredAccountData() {
			t.Fatalf("tried ports %v, selected %d, complete=%v, error=%v", tried, selected.key.dport, result.hasRequiredAccountData(), err)
		}
	})
}

func TestRecoverUDPFlowKeepsIncompletePrimaryWhenNoCandidateSucceeds(t *testing.T) {
	packets := []packet{
		{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, bytes.Repeat([]byte{0xff}, 400))},
		{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30141, syntheticUnrealPayload())},
	}
	flows := collectUDPFlows(packets, 0, nil)
	primary := selectPrimaryUDPFlow(flows)
	initial := udpReport{DecodedItems: 3}
	selected, result, err := recoverUDPFlow(t.Context(), flows, primary, initial, func(udpFlow, func(scanlog.Event) error) (udpReport, error) {
		return udpReport{Characters: []characterItem{{}}, Weapons: []weaponItem{{}}}, nil
	})
	if err != nil || selected.key != primary.key || result.DecodedItems != 3 || len(result.Characters) != 0 {
		t.Fatalf("expected primary report, got port %d with %d items and %d characters, error=%v", selected.key.dport, result.DecodedItems, len(result.Characters), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err = recoverUDPFlow(ctx, flows, primary, initial, func(udpFlow, func(scanlog.Event) error) (udpReport, error) {
		t.Fatal("a cancelled decode must not try another flow")
		return udpReport{}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation", err)
	}
}

func TestSelectPrimaryUDPFlowIgnoresEmptyFlows(t *testing.T) {
	empty := packet{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, nil)}
	flow := selectPrimaryUDPFlow(collectUDPFlows([]packet{empty}, 0, nil))
	if flow.key != (flowKey{}) || len(flow.packets) != 0 || flow.bytes != 0 {
		t.Fatalf("empty flow selected: %+v", flow)
	}
}

func TestRecoverUDPFlowBoundsAttemptsAndBreaksTiesDeterministically(t *testing.T) {
	packets := []packet{{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, bytes.Repeat([]byte{0xff}, 400))}}
	for port := uint16(30150); port > 30144; port-- {
		packets = append(packets, packet{data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, port, syntheticUnrealPayload())})
	}
	flows := collectUDPFlows(packets, 0, nil)
	primary := selectPrimaryUDPFlow(flows)
	attempts := 0
	selected, _, err := recoverUDPFlow(t.Context(), flows, primary, udpReport{}, func(flow udpFlow, _ func(scanlog.Event) error) (udpReport, error) {
		if want := uint16(30145 + attempts); flow.key.dport != want {
			t.Fatalf("tried port %d, want %d", flow.key.dport, want)
		}
		attempts++
		return udpReport{}, nil
	})
	if err != nil || attempts != 5 || selected.key != primary.key {
		t.Fatalf("selected port %d after %d attempts, error=%v", selected.key.dport, attempts, err)
	}
}

func completeUDPTestReport() udpReport {
	return udpReport{DecodedItems: 1, Characters: []characterItem{{}}, Weapons: []weaponItem{{}}}
}

func syntheticUnrealFalsePositives(t *testing.T) [][]byte {
	t.Helper()
	random := rand.New(rand.NewSource(18))
	var matches [][]byte
	for range 10000 {
		payload := make([]byte, 400)
		_, _ = random.Read(payload)
		if _, ok := scannerunreal.ParsePacket(payload); ok {
			matches = append(matches, payload)
			if len(matches) == 2 {
				return matches
			}
		}
	}
	t.Fatal("expected two parser false positives")
	return nil
}

func TestAnalyzeUDPRecoversCompleteAccountData(t *testing.T) {
	dir := t.TempDir()
	writeCatalog := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	equipment := writeCatalog("equipment", `{"items":{"cell_test":{"kind":"module"}}}`)
	characters := writeCatalog("characters", `{"characters":{"1003":{"codename":"Test"}}}`)
	arcs := writeCatalog("arcs", `{"forks":{"fork_test":{"max_star":1}}}`)
	resources := writeCatalog("resources", `{"items":{}}`)
	game := syntheticAccountPackets(t)
	packetOnPort := func(port uint16, payload []byte) packet {
		return packet{data: udpFrame(t, "10.0.0.2", "104.0.0.1", 51000, port, payload)}
	}
	noise := packetOnPort(19318, bytes.Repeat([]byte{0xff}, 1000))
	mixed := append([]packet{noise}, game...)
	for _, port := range []uint16{19319, 19320, 19321, 19322} {
		mixed = append(mixed, packetOnPort(port, bytes.Repeat([]byte{0xff}, 900)))
	}
	mixedWithFalsePositives := append([]packet(nil), mixed...)
	for _, payload := range syntheticUnrealFalsePositives(t) {
		mixedWithFalsePositives = append(mixedWithFalsePositives, packetOnPort(19323, payload))
	}
	mixedWithRejectedRecord := append([]packet(nil), mixedWithFalsePositives...)
	var truncated recordWriter
	truncated.putString("cell_test")
	mixedWithRejectedRecord = append(mixedWithRejectedRecord, packetOnPort(19323, truncated.data))
	flows := collectUDPFlows(mixedWithFalsePositives, 0, nil)
	candidates, _, err := rankUDPRecoveryFlows(t.Context(), flows, selectPrimaryUDPFlow(flows).key)
	if err != nil || len(candidates) < 2 || candidates[0].key.dport != 19323 || candidates[1].key.dport != 30140 {
		t.Fatalf("fixture must rank false positives before the game: %d candidates, error=%v", len(candidates), err)
	}
	partial := game[:len(game)-1]
	partialReport, err := analyzeUDP(t.Context(), partial, 30140, "", equipment, characters, arcs, resources, false, false, nil)
	if err != nil || partialReport.DecodedItems != 1 || len(partialReport.Characters) != 1 || len(partialReport.Weapons) != 0 {
		t.Fatalf("fixture must decode equipment and character only: items=%d, characters=%d, Arcs=%d, error=%v",
			partialReport.DecodedItems, len(partialReport.Characters), len(partialReport.Weapons), err)
	}
	for _, tc := range []struct {
		name                string
		packets             []packet
		port                uint16
		guided              bool
		wantAccount         bool
		wantStages          int
		wantRetries         []string
		wantHeaderRejection bool
	}{
		{"ordinary guided scan", game, 0, true, true, 1, nil, false},
		{"guided scan with game ranked sixth by size", mixed, 0, true, true, 2, []string{"complete"}, false},
		{"guided scan with Unreal false positives", mixedWithFalsePositives, 0, true, true, 2, []string{"rejected", "complete"}, false},
		{"guided scan with recognized equipment rejected at the header", mixedWithRejectedRecord, 0, true, true, 2, []string{"rejected", "complete"}, true},
		{"offline scan retains largest flow", mixed, 0, false, false, 1, nil, false},
		{"explicit port excludes noise", mixed, 30140, true, true, 1, nil, false},
		{"guided scan with no alternative", []packet{noise}, 0, true, false, 1, []string{}, false},
		{"parser match with only partial account data", append([]packet{noise}, partial...), 0, true, false, 1, []string{"rejected"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var transportPacketCounts []int
			var retryStatuses []string
			var retryEquipment []scanlog.Event
			got, err := analyzeUDP(t.Context(), tc.packets, tc.port, "", equipment, characters, arcs, resources, false, tc.guided, func(event scanlog.Event) error {
				if event.Stage == "decode_transport" && event.Status == "started" {
					transportPacketCounts = append(transportPacketCounts, event.Counts["udp_packets"])
				}
				switch event.Stage {
				case "decode_equipment":
					if event.Counts["udp_recovery_attempt"] > 0 && event.Status != "started" {
						retryEquipment = append(retryEquipment, event)
					}
				case "decode_udp_recovery":
					retryStatuses = []string{}
					if event.Counts["udp_recovery_scheduled"] != len(tc.wantRetries) {
						t.Errorf("unexpected recovery selection: %+v", event)
					}
				case "decode_udp_recovery_attempt":
					if event.Status == "started" {
						return nil
					}
					retryStatuses = append(retryStatuses, event.Status)
					if event.Counts["udp_recovery_attempt"] != len(retryStatuses) || event.Counts["udp_packets"] == 0 {
						t.Errorf("unexpected recovery attempt: %+v", event)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(retryStatuses, tc.wantRetries) {
				t.Fatalf("published recovery statuses %#v, want %#v", retryStatuses, tc.wantRetries)
			}
			if len(tc.wantRetries) == 2 && (len(retryEquipment) != 2 ||
				(retryEquipment[0].Counts["rejected_record_header"] > 0) != tc.wantHeaderRejection ||
				(retryEquipment[0].Counts["candidates"] > 0) != tc.wantHeaderRejection ||
				retryEquipment[0].Counts["unique_records"] != 0 ||
				retryEquipment[1].Counts["unique_records"] != 1) {
				t.Fatalf("unexpected equipment diagnostics per attempt: %+v", retryEquipment)
			}
			if len(transportPacketCounts) != tc.wantStages {
				t.Fatalf("published transport attempts %v, want %d", transportPacketCounts, tc.wantStages)
			}
			if !tc.wantAccount {
				if got.DecodedItems != 0 || len(got.Characters) != 0 || len(got.Weapons) != 0 ||
					!strings.HasSuffix(got.Flow, ":19318") {
					t.Fatalf("incomplete alternative replaced the primary report: %+v", got)
				}
				return
			}
			if !strings.HasSuffix(got.Flow, ":30140") || got.Packets != len(game) || got.UnrealPackets == 0 ||
				got.DecodedItems != 1 || len(got.Items) != 1 || got.Items[0].ItemID != "cell_test" ||
				len(got.Characters) != 1 || got.Characters[0].CharacterID != 1003 ||
				len(got.Weapons) != 1 || got.Weapons[0].ForkID != "fork_test" {
				t.Fatalf("unexpected account report: flow=%s, items=%v, characters=%v, Arcs=%v", got.Flow, got.Items, got.Characters, got.Weapons)
			}
			if tc.wantStages == 2 && !reflect.DeepEqual(transportPacketCounts, []int{1, len(game)}) {
				t.Fatalf("published transport packet counts %v, want primary followed by recovered flow", transportPacketCounts)
			}
		})
	}

	t.Run("diagnostic replay shares guided recovery and validation", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			input      []packet
			wantStatus string
		}{
			{"complete", mixed, "complete"},
			{"incomplete", append([]packet{noise}, partial...), "incomplete"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var frames [][]byte
				for _, pkt := range tc.input {
					frame := bytes.Clone(pkt.data)
					binary.BigEndian.PutUint16(frame[16:18], uint16(len(frame)-14))
					frames = append(frames, frame)
				}
				pcap := writeUDPTestCapture(t, frames)
				logPath := filepath.Join(t.TempDir(), "scan.jsonl")
				scanner := os.Getenv("NTE_TEST_PACKAGED_SCANNER")
				args := []string{
					"-replay-guided", "-input", pcap, "-scan-log", logPath, "-catalog", equipment,
					"-character-catalog", characters, "-fork-catalog", arcs, "-resource-catalog", resources,
				}
				if scanner == "" {
					scanner = os.Args[0]
					args = append([]string{"-test.run=^TestUDPReplayProcess$", "--"}, args...)
				}
				cmd := exec.CommandContext(t.Context(), scanner, args...)
				output, err := cmd.CombinedOutput()
				if (err == nil) != (tc.wantStatus == "complete") {
					t.Fatalf("unexpected replay exit: %v, %s", err, output)
				}
				events, err := scanlog.Read(logPath)
				if err != nil || len(events) == 0 {
					t.Fatalf("replay diagnostics missing: %v", err)
				}
				validation := events[len(events)-1]
				if validation.Stage != "validation" || validation.Status != tc.wantStatus {
					t.Fatalf("unexpected replay verdict: %+v", validation)
				}
				data, err := os.ReadFile(logPath)
				if err != nil || bytes.Contains(data, []byte("cell_test")) || bytes.Contains(data, []byte("10.0.0.2")) {
					t.Fatalf("replay log privacy check failed: %v", err)
				}
				if _, err := os.Stat(pcap); err != nil {
					t.Fatalf("replay did not preserve its input: %v", err)
				}
			})
		}
	})

	t.Run("cancelled retry keeps its ordinal", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var stages []string
		_, err := analyzeUDP(ctx, mixed, 0, "", equipment, characters, arcs, resources, false, true, func(event scanlog.Event) error {
			if event.Stage == "decode_udp_recovery_attempt" && event.Counts["udp_recovery_attempt"] == 1 {
				stages = append(stages, event.Status)
				if event.Status == "started" {
					cancel()
				}
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(stages, []string{"started", "failed"}) {
			t.Fatalf("unexpected cancellation evidence: %v, %v", stages, err)
		}
	})
}

func TestUDPReplayProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) && os.Args[i+1] == "-replay-guided" {
			os.Args = append(os.Args[:1], os.Args[i+1:]...)
			flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
			main()
			return
		}
	}
}

func syntheticAccountPackets(t *testing.T) []packet {
	t.Helper()
	writeHeader := func(w *recordWriter, name string, serial uint32) {
		w.putString(name)
		w.putNetID(itemNetID{Solt: 1, Serial: serial})
		w.put(1, 64) // quantity
		w.put(0, 32)
		w.put(500, 64) // creation timestamp
		w.put(0, 64)
	}
	var item, character, arc recordWriter
	writeHeader(&item, "cell_test", 1)
	item.put(0, 16)
	item.put(0, 16)
	item.put(1, 16)
	item.put(0, 32) // level
	item.putNetID(itemNetID{})
	item.put(0, 32) // durability
	item.put(0, 2)  // locked and discarded
	item.put(0, 16)
	item.put(0, 16) // main stat count
	item.put(0, 16) // substat count
	item.putFloat(0)
	item.put(0, 1)
	item.put(0, 32)
	item.put(0, 32) // trailing empty string
	putPlacementTestCharacter(&character, itemNetID{Solt: 1, Serial: 2}, "1003")
	writeHeader(&arc, "fork_test", 3)
	arc.put(0, 16)
	arc.put(1, 16)
	arc.put(1, 32) // level
	arc.put(0, 32) // breakthrough
	arc.put(1, 32) // star

	var packets []packet
	for index, payload := range [][]byte{syntheticUnrealPayload(), item.data, character.data, arc.data} {
		packets = append(packets, packet{
			ts:   float64(index),
			data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51000, 30140, payload),
		})
	}
	return packets
}

func TestMeasureUDPFlow(t *testing.T) {
	packets := []timedUDPPacket{{ts: 10, data: make([]byte, 4)}, {ts: 10.05, data: make([]byte, 7)}, {ts: 10.2, data: make([]byte, 2)}}
	largest, peak, at := measureUDPFlow(packets)
	if largest != 7 || peak != 11 || at != 0 {
		t.Fatalf("measureUDPFlow() = largest %d, peak %d at %f", largest, peak, at)
	}
}

func TestScannerPacketSelectionPreservesSupportedTransports(t *testing.T) {
	udp := udpFrame(t, "10.0.0.2", "20.1.1.1", 51000, 30031, []byte("synthetic"))
	if !scannerPacket(udp) {
		t.Fatal("game UDP filtered out")
	}
	tcp := append([]byte(nil), udp...)
	tcp[23] = 6
	if !scannerPacket(tcp) {
		t.Fatal("game TCP filtered out")
	}
	binary.BigEndian.PutUint16(tcp[34:36], 443)
	binary.BigEndian.PutUint16(tcp[36:38], 51000)
	if scannerPacket(tcp) {
		t.Fatal("unrelated HTTPS retained")
	}
	if scannerPacket([]byte{1, 2, 3}) {
		t.Fatal("truncated frame retained")
	}
}

func udpFrame(t *testing.T, source, destination string, sourcePort, destinationPort uint16, payload []byte) []byte {
	t.Helper()
	frame := make([]byte, 14+20+8+len(payload))
	binary.BigEndian.PutUint16(frame[12:14], 0x0800)
	ip := frame[14:]
	ip[0], ip[9] = 0x45, 17
	copy(ip[12:16], net.ParseIP(source).To4())
	copy(ip[16:20], net.ParseIP(destination).To4())
	udp := ip[20:]
	binary.BigEndian.PutUint16(udp[0:2], sourcePort)
	binary.BigEndian.PutUint16(udp[2:4], destinationPort)
	binary.BigEndian.PutUint16(udp[4:6], uint16(8+len(payload)))
	copy(udp[8:], payload)
	return frame
}
