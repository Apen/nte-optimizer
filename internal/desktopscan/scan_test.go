package desktopscan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	appservice "nte-optimizer/internal/app"
	"nte-optimizer/internal/scanlog"
	"nte-optimizer/internal/scannerlauncher"
)

func TestScannerExportImportsAccountAndPreservesItOnFailure(t *testing.T) {
	stateDir := t.TempDir()
	dataDir := filepath.Join("..", "..", "data")
	opts := scannerlauncher.Options{Seconds: 15, StopPktmonFirst: true}
	launch := func(_ context.Context, _, workspace string, options scannerlauncher.Options) error {
		if workspace != stateDir || options.Seconds != opts.Seconds || !options.StopPktmonFirst {
			t.Fatalf("unexpected scanner request: %+v", options)
		}
		dir := scannerlauncher.OutputDir(workspace)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		for name, payload := range map[string]string{
			"manifest.json":   "{\"format\":\"nte-scan-output\",\"formatVersion\":1,\"generatedAt\":\"2026-09-14T01:02:03Z\"}",
			"characters.json": "[{\"characterId\":1036,\"name\":\"Zankou\"}]",
			"weapons.json":    "[]",
			"equipment.json":  "[]",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(payload), 0600); err != nil {
				return err
			}
		}
		return nil
	}
	var importLock sync.Mutex
	summary, err := runLocked(context.Background(), ".", stateDir, dataDir, opts, &importLock, launch)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.HasImport || summary.Characters != 1 || !summary.SourceGeneratedAt.Equal(time.Date(2026, 9, 14, 1, 2, 3, 0, time.UTC)) {
		t.Fatalf("unexpected import summary: %+v", summary)
	}
	events, err := scanlog.Read(scanlog.Path(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	var requested, complete bool
	for _, event := range events {
		requested = requested || event.Stage == "pktmon_recovery" && event.Status == "requested"
		complete = complete || event.Stage == "import" && event.Status == "complete" && event.Counts["characters"] == 1
	}
	if !requested || !complete {
		t.Fatalf("missing scan diagnostics: %+v", events)
	}
	failed := errors.New("scanner process failed")
	_, err = runLocked(context.Background(), ".", stateDir, dataDir, opts, &importLock, func(context.Context, string, string, scannerlauncher.Options) error {
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("unexpected scan error: %v", err)
	}
	saved, err := appservice.LoadAccountImportSummary(stateDir)
	if err != nil || !saved.HasImport || saved.Characters != 1 || !saved.ImportedAt.Equal(summary.ImportedAt) {
		t.Fatalf("saved import after scan failure: %+v, %v", saved, err)
	}
}
