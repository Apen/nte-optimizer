package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nte-optimizer/internal/buildinfo"
	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/scanlog"
	scannerpcap "nte-optimizer/internal/scanner/pcap"
	scannerunreal "nte-optimizer/internal/scanner/unreal"
)

type packet struct {
	ts   float64
	data []byte
}

type blockReport struct {
	Frame           int      `json:"frame"`
	CompressedBytes int      `json:"compressedBytes"`
	DecodedBytes    int      `json:"decodedBytes"`
	Markers         []string `json:"markers,omitempty"`
	Records         []string `json:"records,omitempty"`
}
type report struct {
	Input                string        `json:"input"`
	RawPackets           int           `json:"rawPackets"`
	UniquePackets        int           `json:"uniquePackets"`
	DuplicateAppearances int           `json:"duplicateAppearances"`
	TCPFlow              string        `json:"tcpFlow"`
	TCPSegments          int           `json:"tcpSegments"`
	TCPReassembledBytes  int           `json:"tcpReassembledBytes"`
	Frames               int           `json:"frames"`
	LZ4BlocksDecoded     int           `json:"lz4BlocksDecoded"`
	LargestDecodedBlock  int           `json:"largestDecodedBlock"`
	Blocks               []blockReport `json:"blocks"`
	UDP                  udpReport     `json:"udp"`
}

type udpReport struct {
	writeDiagnostic      func(scanlog.Event) error
	diagnosticErr        error
	Diagnostics          []scanlog.Event      `json:"-"`
	FurnitureLevels      []nte.FurnitureLevel `json:"furnitureLevels,omitempty"`
	PukaTrainingRank     *uint32              `json:"pukaTrainingRank,omitempty"`
	Flow                 string               `json:"flow"`
	Packets              int                  `json:"packets"`
	PayloadBytes         int                  `json:"payloadBytes"`
	LargestPacket        int                  `json:"largestPacket"`
	PeakBurstBytes       int                  `json:"peakBurstBytes100ms"`
	PeakAtSeconds        float64              `json:"peakAtSeconds"`
	Readable             []string             `json:"readableStrings,omitempty"`
	UnrealPackets        int                  `json:"unrealPackets"`
	UnrealBunches        int                  `json:"unrealBunches"`
	PartialBunches       int                  `json:"partialBunches"`
	Channels             []uint32             `json:"channels,omitempty"`
	Assemblies           int                  `json:"reassembledMessages"`
	AssemblyBytes        int                  `json:"reassembledBytes"`
	AssemblyHints        []string             `json:"reassembledHints,omitempty"`
	UniqueAssemblies     int                  `json:"uniqueReassembledMessages"`
	UniqueAssemblyBytes  int                  `json:"uniqueReassembledBytes"`
	ExportNames          []string             `json:"exportNames,omitempty"`
	ExportBunches        int                  `json:"exportBunches"`
	ExportParseSuccess   int                  `json:"exportParseSuccess"`
	InventoryGUIDs       []uint32             `json:"inventoryGuids,omitempty"`
	InventoryPayloads    int                  `json:"inventoryPayloads"`
	InventoryBytes       int                  `json:"inventoryPayloadBytes"`
	RPC256               int                  `json:"rpc256"`
	RPC256Decoded        int                  `json:"rpc256Decoded"`
	RPC256Owners         []uint32             `json:"rpc256Owners,omitempty"`
	InventoryProperties  []string             `json:"inventoryProperties,omitempty"`
	InventoryGUIDHits    int                  `json:"inventoryGuidBitHits"`
	InventoryHitChannels []uint32             `json:"inventoryHitChannels,omitempty"`
	AtkAddValues         []int                `json:"atkAddValues,omitempty"`
	InventoryContainers  int                  `json:"inventoryContainers"`
	InventoryChildren    []string             `json:"inventoryChildren,omitempty"`
	DecodedItems         int                  `json:"decodedItems"`
	Items                []inventoryItem      `json:"items,omitempty"`
	Characters           []characterItem      `json:"characters,omitempty"`
	Weapons              []weaponItem         `json:"weapons,omitempty"`
	Resources            []resourceItem       `json:"resources,omitempty"`
	CharacterProbes      []characterProbe     `json:"characterProbes,omitempty"`
}

type completedMessage struct {
	data    []byte
	bits    int
	exports bool
	channel uint32
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	input := flag.String("input", "nte-login.pcapng", "capture PCAPNG")
	jsonOut := flag.Bool("json", false, "print JSON output")
	capture := flag.String("capture", "", "start an interactive capture with this name")
	dumpUDP := flag.String("dump-udp", "", "directory for reconstructed UDP messages")
	catalog := flag.String("catalog", "equipment.json", "NTE equipment.json catalog")
	inventoryOut := flag.String("inventory-out", "", "write decoded equipment to this JSON file")
	charactersOut := flag.String("characters-out", "", "write decoded characters to this JSON file")
	characterProbeOut := flag.String("character-probe-out", "", "write unknown character fields to this JSON file")
	characterCatalogPath := flag.String("character-catalog", "characters.json", "NTE characters.json catalog")
	weaponsOut := flag.String("weapons-out", "", "write decoded Arcs to this JSON file")
	forkCatalogPath := flag.String("fork-catalog", "forks.json", "NTE forks.json catalog")
	resourceCatalogPath := flag.String("resource-catalog", "resources.json", "NTE resources.json catalog")
	outputDir := flag.String("output-dir", "", "write all domain JSON files to this directory")
	loginCapture := flag.Bool("login-capture", false, "capture login traffic and export all JSON files")
	captureRoot := flag.String("capture-root", "", "place temporary guided capture files in the input subdirectory of this directory")
	replayGuided := flag.Bool("replay-guided", false, "validate an existing PCAPNG using guided UDP recovery and write only the diagnostic log")
	retainCapture := flag.Bool("retain-capture", false, "keep a private PCAPNG copy outside temporary input for offline diagnosis")
	stopPktmonFirst := flag.Bool("stop-pktmon-first", false, "stop all Pktmon collection before a user-requested recovery scan")
	loginSeconds := flag.Int("login-seconds", 30, "maximum guided capture duration")
	cancelFile := flag.String("cancel-file", "", "file used to signal capture cancellation")
	scanLog := flag.String("scan-log", "", "local privacy-safe scan diagnostic file")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	ctx, cancelFileWatcher := contextWithCancelFile(ctx, *cancelFile)
	defer cancelFileWatcher()
	if *showVersion {
		fmt.Println(buildinfo.String())
		return
	}
	if *stopPktmonFirst && !*loginCapture {
		must(fmt.Errorf("-stop-pktmon-first requires -login-capture"))
	}
	if *retainCapture && !*loginCapture {
		must(fmt.Errorf("-retain-capture requires -login-capture"))
	}
	if *captureRoot != "" && !*loginCapture {
		must(fmt.Errorf("-capture-root requires -login-capture"))
	}
	if *replayGuided && (*loginCapture || *capture != "" || *scanLog == "" || *jsonOut ||
		*dumpUDP != "" || *outputDir != "" || *inventoryOut != "" || *charactersOut != "" ||
		*characterProbeOut != "" || *weaponsOut != "") {
		must(fmt.Errorf("-replay-guided requires a new -scan-log path and accepts no capture or export options"))
	}
	guided := *loginCapture || *replayGuided
	*catalog = resolveDataFile(*catalog, "equipment.json")
	*characterCatalogPath = resolveDataFile(*characterCatalogPath, "characters.json")
	*forkCatalogPath = resolveDataFile(*forkCatalogPath, "forks.json")
	*resourceCatalogPath = resolveDataFile(*resourceCatalogPath, "resources.json")
	if *capture != "" {
		must(captureMode(ctx, *capture))
		return
	}
	if *replayGuided {
		logFile, err := os.OpenFile(*scanLog, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			must(fmt.Errorf("create guided replay log: %w", err))
		}
		must(logFile.Close())
	}
	if err := scanlog.AppendVersion(*scanLog, "diagnostic_log", "complete", nil); err != nil {
		must(&captureDiagnosticError{code: "diagnostic_log_not_writable", err: fmt.Errorf("local scan diagnostic is not writable: %w", err)})
	}
	var observation loginObservation
	logObservation := observationLogger(*scanLog)
	decodeObservation := func(ctx context.Context, flow udpFlow) (udpReport, error) {
		return analyzeUDPFlow(ctx, flow, "", *catalog, *characterCatalogPath, *forkCatalogPath, *resourceCatalogPath, false, nil)
	}
	if *loginCapture {
		_ = scanlog.Append(*scanLog, "capture", "started", nil)
		pcap, err := captureLoginAutoWithProgressAndRecovery(ctx, *captureRoot, "", time.Duration(*loginSeconds)*time.Second, *stopPktmonFirst, func(stage, status string) {
			code := ""
			if stage == "pktmon_status" && status == "already_running" {
				code = "pktmon_already_running"
			}
			_ = scanlog.AppendWithCode(*scanLog, stage, status, code, nil)
			if stage == "capture" && status == "ready" && *scanLog != "" {
				observation = startLoginObservation(ctx, *resourceCatalogPath, decodeObservation, logObservation)
			}
			if stage == "capture" && (status == "window_complete" || status == "interrupted") && observation.stop != nil {
				observation.stop()
			}
		})
		if err != nil {
			_ = scanlog.AppendWithCode(*scanLog, "capture", "failed", captureFailureCode(err), nil)
		}
		must(err)
		_ = scanlog.Append(*scanLog, "capture", "complete", nil)
		*input = pcap
		if *outputDir == "" {
			*outputDir = filepath.Join(filepath.Dir(filepath.Dir(pcap)), "workspace", "scan-output")
		}
		if *retainCapture {
			must(scanlog.Append(*scanLog, "capture_retention", "started", nil))
			_, size, err := retainDiagnosticCapture(pcap, *outputDir)
			if err != nil {
				_ = scanlog.AppendWithCode(*scanLog, "capture_retention", "failed", captureRetentionFailureCode(err), map[string]int{"capture_bytes": int(size), "retention_limit_bytes": maxRetainedCaptureBytes})
				must(err)
			}
			must(scanlog.AppendWithCode(*scanLog, "capture_retention", "complete", "capture_retained", map[string]int{"retained_bytes": int(size)}))
		}
	}

	_ = scanlog.Append(*scanLog, "packet_read", "started", nil)
	packets, selection, err := readSelectedPCAPNG(*input)
	if err != nil {
		code := "capture_file_read_failed"
		if errors.Is(err, scannerpcap.ErrCaptureBudgetExceeded) {
			code = "capture_file_budget_exceeded"
		}
		if errors.Is(err, scannerpcap.ErrCaptureSourceBudgetExceeded) {
			code = "capture_source_budget_exceeded"
		}
		_ = scanlog.AppendWithCode(*scanLog, "packet_read", "failed", code, nil)
	}
	must(err)
	mustScanContext(ctx)
	unique := dedupe(packets)
	_ = scanlog.Append(*scanLog, "packet_read", "complete", map[string]int{"raw_packets": len(packets), "unique_packets": len(unique)})
	must(scanlog.AppendWithCode(*scanLog, "packet_selection", "complete", "capture_protocol_selection", map[string]int{"source_packets": selection.SourcePackets, "selected_packets": selection.SelectedPackets, "filtered_packets": selection.SourcePackets - selection.SelectedPackets}))
	if len(selection.Formats) > 0 {
		must(scanlog.AppendWithCode(*scanLog, "packet_formats", "complete", "capture_link_formats", selection.Formats))
	}
	coverage := captureCoverage(selection, *loginCapture, *loginSeconds)
	must(scanlog.AppendEvent(*scanLog, coverage))
	r := report{Input: *input, RawPackets: len(packets), UniquePackets: len(unique), DuplicateAppearances: len(packets) - len(unique)}
	_ = scanlog.Append(*scanLog, "decode", "started", nil)
	r.UDP, err = analyzeUDP(ctx, unique, 0, *dumpUDP, *catalog, *characterCatalogPath, *forkCatalogPath, *resourceCatalogPath, *characterProbeOut != "", guided, func(event scanlog.Event) error {
		return scanlog.AppendEvent(*scanLog, event)
	})
	if err != nil {
		_ = scanlog.AppendWithCode(*scanLog, "decode", "failed", "decode_failed", nil)
	}
	must(err)
	_ = scanlog.Append(*scanLog, "decode", "complete", map[string]int{"udp_packets": r.UDP.Packets, "equipment": r.UDP.DecodedItems, "characters": len(r.UDP.Characters), "arcs": len(r.UDP.Weapons), "resources": len(r.UDP.Resources)})
	observation.finish(ctx, unique, r.UDP, decodeObservation, logObservation)
	mustScanContext(ctx)
	if guided && !r.UDP.hasRequiredAccountData() {
		_ = scanlog.AppendWithCode(*scanLog, "validation", "incomplete", "capture_incomplete", map[string]int{
			"udp_packets": r.UDP.Packets,
			"equipment":   r.UDP.DecodedItems,
			"characters":  len(r.UDP.Characters),
			"arcs":        len(r.UDP.Weapons),
		})
		message := fmt.Sprintf("incomplete capture: equipment=%d, characters=%d, Arcs=%d", r.UDP.DecodedItems, len(r.UDP.Characters), len(r.UDP.Weapons))
		if *loginCapture {
			message += "; start another guided scan and log in while the capture is active"
		}
		must(errors.New(message))
	}
	if *replayGuided {
		must(scanlog.Append(*scanLog, "validation", "complete", nil))
		return
	}
	if *inventoryOut != "" {
		b, err := json.MarshalIndent(r.UDP.Items, "", "  ")
		must(err)
		must(os.WriteFile(*inventoryOut, b, 0644))
	}
	if *charactersOut != "" {
		b, err := json.MarshalIndent(r.UDP.Characters, "", "  ")
		must(err)
		must(os.WriteFile(*charactersOut, b, 0644))
	}
	if *characterProbeOut != "" {
		b, err := json.MarshalIndent(r.UDP.CharacterProbes, "", "  ")
		must(err)
		must(os.WriteFile(*characterProbeOut, append(b, '\n'), 0644))
	}
	if *weaponsOut != "" {
		b, err := json.MarshalIndent(r.UDP.Weapons, "", "  ")
		must(err)
		must(os.WriteFile(*weaponsOut, b, 0644))
	}
	key, segs := scannerpcap.LargestInboundTCPFlow(toScannerPackets(unique), 30031)
	var frames [][]byte
	if len(segs) > 0 {
		stream, reErr := scannerpcap.Reassemble(segs)
		must(reErr)
		r.TCPFlow = key.String()
		r.TCPSegments = len(segs)
		r.TCPReassembledBytes = len(stream)
		frames, err = scannerunreal.ExtractFrames(stream)
		must(err)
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
	if *outputDir != "" {
		mustScanContext(ctx)
		err := writeOutputDir(*outputDir, &r)
		if r.UDP.diagnosticErr != nil {
			fmt.Fprintln(os.Stderr, "diagnostic_log_not_writable")
		}
		must(err)
	}
	if *loginCapture {
		err := removeCaptureFiles(*input)
		if err != nil {
			_ = scanlog.AppendWithCode(*scanLog, "cleanup", "failed", "capture_cleanup_failed", nil)
		}
		must(err)
		_ = scanlog.Append(*scanLog, "cleanup", "complete", nil)
		fmt.Printf("Validated login export written to %s\n", *outputDir)
	}
	if *jsonOut {
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Println(string(b))
		return
	}
	fmt.Printf("NTE scanner\nCapture: %s\npktmon packets: %d raw, %d unique (%d duplicates)\nFlow: %s\nReassembled TCP: %d bytes (%d segments)\nFrames: %d\nDecoded LZ4 blocks: %d\nLargest block: %d bytes\n", r.Input, r.RawPackets, r.UniquePackets, r.DuplicateAppearances, r.TCPFlow, r.TCPReassembledBytes, r.TCPSegments, r.Frames, r.LZ4BlocksDecoded, r.LargestDecodedBlock)
	fmt.Printf("Primary UDP flow: %s\nUDP: %d packets, %d payload bytes; largest packet %d; 100 ms peak %d bytes at +%.3fs\n", r.UDP.Flow, r.UDP.Packets, r.UDP.PayloadBytes, r.UDP.LargestPacket, r.UDP.PeakBurstBytes, r.UDP.PeakAtSeconds)
	if len(r.UDP.Readable) > 0 {
		fmt.Printf("UDP strings: %s\n", strings.Join(r.UDP.Readable, ", "))
	}
	fmt.Printf("Recognized Unreal data: %d packets, %d bunches, %d fragments; channels: %v\n", r.UDP.UnrealPackets, r.UDP.UnrealBunches, r.UDP.PartialBunches, r.UDP.Channels)
	fmt.Printf("Reassembled fragmented messages: %d (%d bytes), including %d unique (%d bytes); hints: %v\n", r.UDP.Assemblies, r.UDP.AssemblyBytes, r.UDP.UniqueAssemblies, r.UDP.UniqueAssemblyBytes, r.UDP.AssemblyHints)
	if len(r.UDP.ExportNames) > 0 {
		fmt.Printf("Exports Unreal (%d): %s\n", len(r.UDP.ExportNames), strings.Join(r.UDP.ExportNames, ", "))
	}
	fmt.Printf("Export-marked blocks: %d; decoded blocks: %d\n", r.UDP.ExportBunches, r.UDP.ExportParseSuccess)
	fmt.Printf("InventoryComponent GUID: %v\n", r.UDP.InventoryGUIDs)
	fmt.Printf("InventoryComponent payloads: %d blocks (%d bytes)\n", r.UDP.InventoryPayloads, r.UDP.InventoryBytes)
	fmt.Printf("RPC PlayerState/256: %d, decoded containers: %d, owners: %v; inventory properties: %v\n", r.UDP.RPC256, r.UDP.RPC256Decoded, r.UDP.RPC256Owners, r.UDP.InventoryProperties)
	fmt.Printf("Bit-exact inventory GUID references: %d; channels: %v\n", r.UDP.InventoryGUIDHits, r.UDP.InventoryHitChannels)
	fmt.Printf("Decoded Hotta Inventory containers: %d\n", r.UDP.InventoryContainers)
	fmt.Printf("InventoryComponent child export objects: %d\n", len(r.UDP.InventoryChildren))
	fmt.Printf("Decoded equipment items: %d\n", r.UDP.DecodedItems)
	fmt.Printf("Decoded characters: %d\n", len(r.UDP.Characters))
	fmt.Printf("Decoded Arcs: %d\n", len(r.UDP.Weapons))
	fmt.Printf("Decoded resources: %d\n", len(r.UDP.Resources))
	for _, b := range r.Blocks {
		if len(b.Markers) > 0 {
			fmt.Printf("  frame %d: %d -> %d bytes; components: %s\n", b.Frame, b.CompressedBytes, b.DecodedBytes, strings.Join(b.Markers, ", "))
		}
		if len(b.Records) > 0 {
			fmt.Printf("  records frame %d (%d): %s\n", b.Frame, len(b.Records), strings.Join(b.Records, ", "))
		}
	}
}

func mustScanContext(ctx context.Context) {
	if err := ctx.Err(); err != nil {
		must(fmt.Errorf("scan cancelled: %w", err))
	}
}

func resolveDataFile(value, defaultName string) string {
	if value != defaultName {
		return value
	}
	if exe, err := os.Executable(); err == nil {
		candidate := datafiles.New(filepath.Join(filepath.Dir(exe), "data")).DecodeCatalog(defaultName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		candidate = filepath.Join(filepath.Dir(exe), "data", defaultName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		candidate := datafiles.New(filepath.Join(cwd, "data")).DecodeCatalog(defaultName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		candidate = filepath.Join(cwd, "data", defaultName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return value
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

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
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
