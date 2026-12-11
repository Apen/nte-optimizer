package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/scanlog"
	scannerpcap "nte-optimizer/internal/scanner/pcap"
)

// Run captures or replays account data, validates it and writes any requested outputs.
func Run(ctx context.Context, opts Options, output, errorOutput io.Writer) error {
	ctx, cancel := contextWithCancelFile(ctx, opts.CancelFile)
	defer cancel()
	if opts.StopPktmonFirst && !opts.LoginCapture {
		return fmt.Errorf("-stop-pktmon-first requires -login-capture")
	}
	if opts.RetainCapture && !opts.LoginCapture {
		return fmt.Errorf("-retain-capture requires -login-capture")
	}
	if opts.CaptureRoot != "" && !opts.LoginCapture {
		return fmt.Errorf("-capture-root requires -login-capture")
	}
	if opts.ReplayGuided && (opts.LoginCapture || opts.Capture != "" || opts.ScanLog == "" || opts.JSON ||
		opts.DumpUDP != "" || opts.OutputDir != "" || opts.InventoryOutput != "" || opts.CharactersOutput != "" ||
		opts.CharacterProbeOutput != "" || opts.ArcsOutput != "") {
		return fmt.Errorf("-replay-guided requires a new -scan-log path and accepts no capture or export options")
	}
	guided := opts.LoginCapture || opts.ReplayGuided
	opts.EquipmentCatalog = resolveDataFile(opts.EquipmentCatalog, "equipment.json")
	opts.CharacterCatalog = resolveDataFile(opts.CharacterCatalog, "characters.json")
	opts.ArcCatalog = resolveDataFile(opts.ArcCatalog, "forks.json")
	opts.ResourceCatalog = resolveDataFile(opts.ResourceCatalog, "resources.json")
	if opts.Capture != "" {
		return captureMode(ctx, opts.Capture)
	}
	if opts.ReplayGuided {
		logFile, err := os.OpenFile(opts.ScanLog, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("create guided replay log: %w", err)
		}
		if err := logFile.Close(); err != nil {
			return err
		}
	}
	if err := scanlog.AppendVersion(opts.ScanLog, "diagnostic_log", "complete", nil); err != nil {
		return &captureDiagnosticError{code: "diagnostic_log_not_writable", err: fmt.Errorf("local scan diagnostic is not writable: %w", err)}
	}
	var observation loginObservation
	logObservation := observationLogger(opts.ScanLog)
	decodeObservation := func(ctx context.Context, flow udpFlow) (udpReport, error) {
		return analyzeUDPFlow(ctx, flow, "", opts.EquipmentCatalog, opts.CharacterCatalog, opts.ArcCatalog, opts.ResourceCatalog, false, nil)
	}
	if opts.LoginCapture {
		_ = scanlog.Append(opts.ScanLog, "capture", "started", nil)
		pcap, err := captureLoginAutoWithProgressAndRecovery(ctx, opts.CaptureRoot, "", time.Duration(opts.LoginSeconds)*time.Second, opts.StopPktmonFirst, func(stage, status string) {
			code := ""
			if stage == "pktmon_status" && status == "already_running" {
				code = "pktmon_already_running"
			}
			_ = scanlog.AppendWithCode(opts.ScanLog, stage, status, code, nil)
			if stage == "capture" && status == "ready" && opts.ScanLog != "" {
				observation = startLoginObservation(ctx, opts.ResourceCatalog, decodeObservation, logObservation)
			}
			if stage == "capture" && (status == "window_complete" || status == "interrupted") && observation.stop != nil {
				observation.stop()
			}
		})
		if err != nil {
			_ = scanlog.AppendWithCode(opts.ScanLog, "capture", "failed", captureFailureCode(err), nil)
		}
		if err != nil {
			return err
		}
		_ = scanlog.Append(opts.ScanLog, "capture", "complete", nil)
		opts.Input = pcap
		if opts.OutputDir == "" {
			opts.OutputDir = filepath.Join(filepath.Dir(filepath.Dir(pcap)), "workspace", "scan-output")
		}
		if opts.RetainCapture {
			if err := scanlog.Append(opts.ScanLog, "capture_retention", "started", nil); err != nil {
				return err
			}
			_, size, err := retainDiagnosticCapture(pcap, opts.OutputDir)
			if err != nil {
				_ = scanlog.AppendWithCode(opts.ScanLog, "capture_retention", "failed", captureRetentionFailureCode(err), map[string]int{"capture_bytes": int(size), "retention_limit_bytes": maxRetainedCaptureBytes})
				if err != nil {
					return err
				}
			}
			if err := scanlog.AppendWithCode(opts.ScanLog, "capture_retention", "complete", "capture_retained", map[string]int{"retained_bytes": int(size)}); err != nil {
				return err
			}
		}
	}

	_ = scanlog.Append(opts.ScanLog, "packet_read", "started", nil)
	packets, selection, err := readSelectedPCAPNG(opts.Input)
	if err != nil {
		code := "capture_file_read_failed"
		if errors.Is(err, scannerpcap.ErrCaptureBudgetExceeded) {
			code = "capture_file_budget_exceeded"
		}
		if errors.Is(err, scannerpcap.ErrCaptureSourceBudgetExceeded) {
			code = "capture_source_budget_exceeded"
		}
		_ = scanlog.AppendWithCode(opts.ScanLog, "packet_read", "failed", code, nil)
	}
	if err != nil {
		return err
	}
	if err := scanContextError(ctx); err != nil {
		return err
	}
	unique := dedupe(packets)
	_ = scanlog.Append(opts.ScanLog, "packet_read", "complete", map[string]int{"raw_packets": len(packets), "unique_packets": len(unique)})
	if err := scanlog.AppendWithCode(opts.ScanLog, "packet_selection", "complete", "capture_protocol_selection", map[string]int{"source_packets": selection.SourcePackets, "selected_packets": selection.SelectedPackets, "filtered_packets": selection.SourcePackets - selection.SelectedPackets}); err != nil {
		return err
	}
	if len(selection.Formats) > 0 {
		if err := scanlog.AppendWithCode(opts.ScanLog, "packet_formats", "complete", "capture_link_formats", selection.Formats); err != nil {
			return err
		}
	}
	coverage := captureCoverage(selection, opts.LoginCapture, opts.LoginSeconds)
	if err := scanlog.AppendEvent(opts.ScanLog, coverage); err != nil {
		return err
	}
	r := report{Input: opts.Input, RawPackets: len(packets), UniquePackets: len(unique), DuplicateAppearances: len(packets) - len(unique)}
	_ = scanlog.Append(opts.ScanLog, "decode", "started", nil)
	r.UDP, err = analyzeUDP(ctx, unique, 0, opts.DumpUDP, opts.EquipmentCatalog, opts.CharacterCatalog, opts.ArcCatalog, opts.ResourceCatalog, opts.CharacterProbeOutput != "", guided, func(event scanlog.Event) error {
		return scanlog.AppendEvent(opts.ScanLog, event)
	})
	if err != nil {
		_ = scanlog.AppendWithCode(opts.ScanLog, "decode", "failed", "decode_failed", nil)
	}
	if err != nil {
		return err
	}
	_ = scanlog.Append(opts.ScanLog, "decode", "complete", map[string]int{"udp_packets": r.UDP.Packets, "equipment": r.UDP.DecodedItems, "characters": len(r.UDP.Characters), "arcs": len(r.UDP.Weapons), "resources": len(r.UDP.Resources)})
	observation.finish(ctx, unique, r.UDP, decodeObservation, logObservation)
	if err := scanContextError(ctx); err != nil {
		return err
	}
	if guided && !r.UDP.hasRequiredAccountData() {
		_ = scanlog.AppendWithCode(opts.ScanLog, "validation", "incomplete", "capture_incomplete", map[string]int{
			"udp_packets": r.UDP.Packets,
			"equipment":   r.UDP.DecodedItems,
			"characters":  len(r.UDP.Characters),
			"arcs":        len(r.UDP.Weapons),
		})
		message := fmt.Sprintf("incomplete capture: equipment=%d, characters=%d, Arcs=%d", r.UDP.DecodedItems, len(r.UDP.Characters), len(r.UDP.Weapons))
		if opts.LoginCapture {
			message += "; start another guided scan and log in while the capture is active"
		}
		return errors.New(message)
	}
	if opts.ReplayGuided {
		return scanlog.Append(opts.ScanLog, "validation", "complete", nil)
	}
	if opts.InventoryOutput != "" {
		b, err := json.MarshalIndent(r.UDP.Items, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(opts.InventoryOutput, b, 0644); err != nil {
			return err
		}
	}
	if opts.CharactersOutput != "" {
		b, err := json.MarshalIndent(r.UDP.Characters, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(opts.CharactersOutput, b, 0644); err != nil {
			return err
		}
	}
	if opts.CharacterProbeOutput != "" {
		b, err := json.MarshalIndent(r.UDP.CharacterProbes, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(opts.CharacterProbeOutput, append(b, '\n'), 0644); err != nil {
			return err
		}
	}
	if opts.ArcsOutput != "" {
		b, err := json.MarshalIndent(r.UDP.Weapons, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(opts.ArcsOutput, b, 0644); err != nil {
			return err
		}
	}
	if err := decodeTCP(&r, unique); err != nil {
		return err
	}
	if opts.OutputDir != "" {
		if err := scanContextError(ctx); err != nil {
			return err
		}
		err := writeOutputDir(opts.OutputDir, &r)
		if r.UDP.diagnosticErr != nil {
			fmt.Fprintln(errorOutput, "diagnostic_log_not_writable")
		}
		if err != nil {
			return err
		}
	}
	if opts.LoginCapture {
		err := removeCaptureFiles(opts.Input)
		if err != nil {
			_ = scanlog.AppendWithCode(opts.ScanLog, "cleanup", "failed", "capture_cleanup_failed", nil)
		}
		if err != nil {
			return err
		}
		_ = scanlog.Append(opts.ScanLog, "cleanup", "complete", nil)
		fmt.Fprintf(output, "Validated login export written to %s\n", opts.OutputDir)
	}
	if opts.JSON {
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Fprintln(output, string(b))
		return nil
	}
	printReport(output, r)
	return nil
}

func scanContextError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("scan cancelled: %w", err)
	}
	return nil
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
