package desktopscan

import (
	"context"
	"errors"
	"fmt"
	"sync"

	appservice "nte-optimizer/internal/app"
	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/scanlog"
	"nte-optimizer/internal/scannerlauncher"
)

// Run acquires the account's scan lock before starting the shared workflow.
func Run(ctx context.Context, projectDir, stateDir, dataDir, language string, opts scannerlauncher.Options) (appservice.AccountImportSummary, error) {
	if _, err := locale.Load(dataDir, language); err != nil {
		return appservice.AccountImportSummary{}, err
	}
	release, err := scannerlauncher.AcquireScanLock(stateDir)
	if err != nil {
		return appservice.AccountImportSummary{}, err
	}
	defer release()
	return RunLocked(ctx, projectDir, stateDir, dataDir, opts, nil)
}

// RunLocked captures and imports while the caller owns the account's scan lock.
// An optional lock serializes the final account write with other desktop writes.
func RunLocked(ctx context.Context, projectDir, stateDir, dataDir string, opts scannerlauncher.Options, importLock sync.Locker) (appservice.AccountImportSummary, error) {
	return runLocked(ctx, projectDir, stateDir, dataDir, opts, importLock, scannerlauncher.RunContextWithOptions)
}

func runLocked(ctx context.Context, projectDir, stateDir, dataDir string, opts scannerlauncher.Options, importLock sync.Locker, launch func(context.Context, string, string, scannerlauncher.Options) error) (appservice.AccountImportSummary, error) {
	logPath := scanlog.Path(stateDir)
	if err := scanlog.Start(logPath, opts.Seconds); err != nil {
		return appservice.AccountImportSummary{}, fmt.Errorf("start local scan diagnostic: %w", err)
	}
	if opts.StopPktmonFirst {
		if err := scanlog.Append(logPath, "pktmon_recovery", "requested", nil); err != nil {
			return appservice.AccountImportSummary{}, fmt.Errorf("record Pktmon recovery request: %w", err)
		}
	}
	scanErr := launch(ctx, projectDir, stateDir, opts)
	if scanErr != nil {
		events, readErr := scanlog.Read(logPath)
		if readErr != nil || !hasScanFailure(events) {
			_ = scanlog.AppendWithCode(logPath, "scanner", "failed", scannerlauncher.ErrorCode(scanErr), nil)
		}
		return appservice.AccountImportSummary{}, scanErr
	}
	_ = scanlog.Append(logPath, "import", "started", nil)
	if importLock != nil {
		importLock.Lock()
		defer importLock.Unlock()
	}

	summary, diagnostics, err := appservice.ImportDecodedWithDiagnostics(scannerlauncher.OutputDir(stateDir), stateDir, dataDir)
	var diagnosticErr error
	for _, event := range diagnostics {
		if logErr := scanlog.AppendWithCode(logPath, event.Stage, event.Status, event.Code, event.Counts); logErr != nil && diagnosticErr == nil {
			diagnosticErr = logErr
		}
	}
	if err != nil {
		_ = scanlog.AppendWithCode(logPath, "import", "failed", "import_failed", nil)
		return summary, err
	}
	_ = scanlog.Append(logPath, "import", "complete", map[string]int{"characters": summary.Characters, "modules": summary.Modules, "cartridges": summary.Cartridges, "arcs": summary.Weapons})
	if diagnosticErr != nil {
		return summary, diagnosticErr
	}
	return summary, nil
}

func hasScanFailure(events []scanlog.Event) bool {
	for _, event := range events {
		if event.Status == "failed" || event.Status == "incomplete" || event.Status == "already_running" {
			return true
		}
	}
	return false
}

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	code := "scan_failed"
	if errors.Is(err, scannerlauncher.ErrScanAlreadyRunning) {
		code = "scan_busy"
	}
	var diagnostic *scannerlauncher.DiagnosticError
	if errors.As(err, &diagnostic) {
		switch diagnostic.Code {
		case "state_not_writable", "output_not_writable":
			code = "scan_diagnostic_unavailable"
		}
	}
	return apperrors.New(code, err)
}
