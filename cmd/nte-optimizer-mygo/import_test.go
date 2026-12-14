package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/desktopscan"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/scanlog"
	"nte-optimizer/internal/scannerlauncher"
)

func TestImportNativeOptionsRecoveryAndClipboard(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	var calls []scannerlauncher.Options
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		model := newImportModel(app.AccountImportSummary{})
		model.captureDirectory = filepath.Join("custom", "workspace", "diagnostic-captures")
		model.start = func(opts scannerlauncher.Options) {
			calls = append(calls, opts)
			switch len(calls) {
			case 1:
				model.failure.Set(scanErrorKey(scannerlauncher.ErrScanAlreadyRunning, false))
				model.events.Set([]scanlog.Event{{Time: "2026-09-23T09:59:15Z", Stage: "pktmon_status", Status: "failed", Code: "pktmon_status_unknown", Version: "v0.1.22", Counts: map[string]int{"equipment": 0}}})
			case 2:
				model.failure.Set("")
				model.events.Set([]scanlog.Event{
					{Time: "2026-09-23T10:00:15Z", Stage: "pktmon_recovery", Status: "complete"},
					{Time: "2026-09-23T10:00:16Z", Stage: "decode_furniture", Status: "partial", Code: "furniture_rejected", Counts: map[string]int{"rejected_lz4": 2}},
				})
				model.summary.Set(&app.AccountImportSummary{HasImport: true, ImportedAt: time.Date(2026, 9, 23, 10, 0, 15, 0, time.UTC), Characters: 4, Modules: 10, Cartridges: 6, Weapons: 3})
			}
		}
		importView(model, labels, "fr")
	}, 1000, 1450)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v; view: %v", err, tester.Texts())
		}
	}
	if !tester.HasExactText(labels["no_account_data"]) {
		t.Fatal("missing empty import summary")
	}
	if _, ok := tester.Find(labels["scan_retain_capture"]); ok {
		t.Fatal("diagnostics options unexpectedly open")
	}
	click(labels["scan_start"])
	if len(calls) != 1 || calls[0] != (scannerlauncher.Options{Seconds: 35}) {
		t.Fatalf("default scan options: %+v", calls)
	}
	if !tester.HasExactText(labels["scan_error_busy"]) || !tester.HasExactText(labels["scan_recovery_warning"]) {
		t.Fatalf("scan failure or recovery prompt missing: %v", tester.Texts())
	}
	click(labels["copy"])
	copied := tester.Clipboard()
	for _, text := range []string{"[pktmon_status_unknown]", "v0.1.22", labels["scan_log_count_equipment"] + ": 0"} {
		if !strings.Contains(copied, text) {
			t.Fatalf("clipboard missing %q in %q", text, copied)
		}
	}
	click(labels["scan_duration"])
	click("45 s")
	click(labels["scan_diagnostics_options"])
	click(labels["scan_retain_capture"])
	tester.Advance(time.Second)
	if !strings.Contains(strings.Join(tester.Texts(), " "), filepath.Join("custom", "workspace", "diagnostic-captures")) {
		t.Fatal("capture help did not show the current directory")
	}
	snapshotLayout(t, tester, "scan-recovery-options-fr.png")
	click(labels["scan_recovery_button"])
	if len(calls) != 2 || calls[1] != (scannerlauncher.Options{Seconds: 45, RetainCapture: true, StopPktmonFirst: true}) {
		t.Fatalf("recovery options: %+v", calls)
	}
	if tester.HasExactText(labels["scan_recovery_warning"]) || tester.HasExactText(labels["no_account_data"]) {
		t.Fatalf("import summary not refreshed: %v", tester.Texts())
	}
	for _, part := range []string{labels["scan_log_stage_decode_furniture"], labels["scan_log_status_partial"], labels["scan_log_code_furniture_rejected"], labels["scan_log_count_rejected_lz4"] + ": 2"} {
		if part == "" || !strings.Contains(strings.Join(tester.Texts(), "\n"), part) {
			t.Fatalf("completed import hid diagnostic %q", part)
		}
	}
	click(labels["copy"])
	if !strings.Contains(tester.Clipboard(), "[furniture_rejected]") {
		t.Fatal("copied log lost the partial import diagnostic")
	}
}

func TestImportRecoveryTracksLatestRequestAndCompletion(t *testing.T) {
	events := []scanlog.Event{{Stage: "pktmon_status", Status: "already_running"}, {Stage: "pktmon_recovery", Status: "complete"}}
	if canRecoverScan(events) {
		t.Fatal("finished recovery still offered")
	}
	events = append(events, scanlog.Event{Stage: "pktmon_recovery", Status: "requested"})
	if !canRecoverScan(events) {
		t.Fatal("interrupted recovery cannot be retried")
	}
}

func TestNativeImportCompletesInTheNewLanguageAndRefreshesTheRoster(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	en, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	fr, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	workspace := t.TempDir()
	accountDir := filepath.Join(workspace, "workspace")
	if err := os.Mkdir(accountDir, 0700); err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(accountDir, "account_snapshot.json")
	oldSnapshot := []byte(`{"schema_version":1,"inventory":{},"state":{"characters":[{"characterId":1036,"name":"Zankou","level":25,"breakthroughLevel":1}]}}`)
	if err := os.WriteFile(snapshotPath, oldSnapshot, 0600); err != nil {
		t.Fatal(err)
	}
	type startedScan struct {
		language string
		options  scannerlauncher.Options
	}
	started := make(chan startedScan, 1)
	release := make(chan struct{})
	p := prototype{service: app.NewOptimizerService(data), catalog: en, lang: "en", workspace: workspace, ctx: ctx, workers: &workers}
	tester := ui.NewTester(func() {
		catalog := ui.NewSignalFunc(en, nil)
		page, selected := ui.NewSignal("import"), ui.NewSignal(0)
		imported := ui.NewSignal(0)
		model := p.accountImport(func() string { return catalog.Peek().Locale }, func() {
			imported.Update(func(value int) int { return value + 1 })
		}, func(ctx context.Context, _, state, dataDir, lang string, opts scannerlauncher.Options) (app.AccountImportSummary, error) {
			started <- startedScan{language: lang, options: opts}
			select {
			case <-ctx.Done():
				return app.AccountImportSummary{}, ctx.Err()
			case <-release:
			}
			path := scannerlauncher.OutputDir(state)
			if err := os.MkdirAll(path, 0700); err != nil {
				return app.AccountImportSummary{}, err
			}
			for name, payload := range map[string]string{
				"manifest.json":   `{"format":"nte-scan-output","formatVersion":1,"generatedAt":"2026-09-14T01:02:03Z"}`,
				"characters.json": `[{"characterId":1036,"name":"Zankou","level":70,"breakthroughLevel":5},{"characterId":1004,"name":"Lacrimosa","level":65}]`,
				"weapons.json":    `[]`,
				"equipment.json":  `[]`,
			} {
				if err := os.WriteFile(filepath.Join(path, name), []byte(payload), 0600); err != nil {
					return app.AccountImportSummary{}, err
				}
			}
			return app.ImportDecodedWithSummary(path, state, dataDir)
		})
		ui.Dynamic(func() {
			current := p
			current.catalog = catalog.Get()
			current.lang = current.catalog.Locale
			current.desktopLanguage(page, selected, imported, model, func(lang string) {
				if lang == "fr" && current.lang != lang {
					catalog.Set(fr)
				}
			})
		})
	}, 1180, 900)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	click(en.UI["scan_duration"])
	click("180 s")
	click(en.UI["scan_diagnostics_options"])
	click(en.UI["scan_retain_capture"])
	click(en.UI["scan_start"])
	select {
	case scan := <-started:
		if scan.language != "en" || scan.options != (scannerlauncher.Options{Seconds: 180, RetainCapture: true}) {
			t.Fatalf("scanner started with unexpected language or options: %+v", scan)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("scanner did not start")
	}
	click(en.UI["language"])
	click(en.UI["language_fr"])
	if !tester.HasExactText(fr.UI["scan_running"]) || !tester.HasExactText(fr.UI["scan_waiting"]) {
		t.Fatalf("active import was lost on language change: %v", tester.Texts())
	}
	if retain, ok := tester.AccessByRole(ui.RoleCheckBox, fr.UI["scan_retain_capture"]); !ok || !retain.Checked || !retain.Disabled {
		t.Fatalf("changing language lost the selected diagnostic options: %v", tester.Texts())
	}
	if duration, ok := tester.AccessByRole(ui.RolePopUpButton, fr.UI["scan_duration"]); !ok || !duration.Disabled || !tester.HasExactText("180 s") {
		t.Fatalf("changing language lost the scan duration: %+v", duration)
	}
	waitFor := func(label string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !tester.HasExactText(label) && time.Now().Before(deadline) {
			tester.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		if !tester.HasExactText(label) {
			t.Fatalf("missing %q: %v", label, tester.Texts())
		}
	}
	click(fr.UI["nav_characters"])
	click(fr.UI["game_state"] + " · Zankou")
	waitFor(fr.UI["level"] + " 25 · " + fr.UI["breakthrough"] + " 1")
	close(release)
	waitFor(fr.UI["level"] + " 70 · " + fr.UI["breakthrough"] + " 5")
	click(fr.UI["nav_import"])
	finished := strings.NewReplacer("{characters}", "2", "{pieces}", "0", "{arcs}", "0").Replace(fr.UI["scan_finished"])
	waitFor(finished)
	if _, ok := tester.AccessByRole(ui.RoleCheckBox, fr.UI["scan_retain_capture"]); ok {
		t.Fatalf("returning to Import did not restore its default options: %v", tester.Texts())
	}
	if !tester.HasExactText(defaultScanDuration) {
		t.Fatalf("returning to Import did not reset the scan duration: %v", tester.Texts())
	}
	summary, err := app.LoadAccountImportSummary(workspace)
	if err != nil || summary.Characters != 2 || !summary.SourceGeneratedAt.Equal(time.Date(2026, 9, 14, 1, 2, 3, 0, time.UTC)) {
		t.Fatalf("the real importer did not persist the expected account: %+v, %v", summary, err)
	}
	click(fr.UI["nav_characters"])
	if !tester.HasExactText("Zankou") || !tester.HasExactText("Lacrimosa") {
		t.Fatalf("new roster did not refresh after import: %v", tester.Texts())
	}
}

func TestNativeIncompleteScanLogUsesKnownDiagnosticFields(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	const unexpected = "UNEXPECTED LOCAL CONTENT"
	event := scanlog.Event{
		Time: unexpected, Stage: "validation", Status: "incomplete", Version: unexpected, Code: unexpected,
		Counts: map[string]int{"equipment": 0, unexpected: 12345},
	}
	for _, copied := range []bool{false, true} {
		line := scanLogLine(catalog.UI, event, copied, "fr")
		if strings.Contains(line, unexpected) || strings.Contains(line, "12345") ||
			!strings.Contains(line, catalog.UI["scan_log_status_incomplete"]) ||
			!strings.Contains(line, catalog.UI["scan_log_count_equipment"]+": 0") {
			t.Fatalf("unexpected incomplete scan diagnostic: %q", line)
		}
	}
}

func TestNativeImportRetriesAfterWorkspaceScanLock(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	workspace := t.TempDir()
	p := prototype{service: app.NewOptimizerService(data), workspace: workspace, ctx: ctx, workers: &workers}
	release, err := scannerlauncher.AcquireScanLock(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if release != nil {
			release()
		}
	}()

	attempts := make(chan scannerlauncher.Options, 2)
	imported := 0
	labels := catalog.UI
	tester := ui.NewTester(func() {
		model := p.accountImport(func() string { return "fr" }, func() { imported++ },
			func(ctx context.Context, project, state, data, lang string, opts scannerlauncher.Options) (app.AccountImportSummary, error) {
				attempts <- opts
				if !opts.RetainCapture {
					return desktopscan.Run(ctx, project, state, data, lang, opts)
				}
				return app.AccountImportSummary{HasImport: true, Characters: 3}, nil
			})
		importView(model, labels, "fr")
	}, 1100, 1150)
	defer tester.Close()
	click := func(key string) {
		t.Helper()
		if err := tester.Click(labels[key]); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	wait := func(label string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !tester.HasExactText(label) && time.Now().Before(deadline) {
			tester.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		if !tester.HasExactText(label) {
			t.Fatalf("missing %q: %v", label, tester.Texts())
		}
	}

	click("scan_start")
	wait(labels["scan_error_busy"])
	if got := <-attempts; got != (scannerlauncher.Options{Seconds: 35}) {
		t.Fatalf("default options: %+v", got)
	}
	if imported != 0 || !tester.HasExactText(labels["no_account_data"]) {
		t.Fatal("blocked scan changed the account summary")
	}

	release()
	release = nil
	click("scan_diagnostics_options")
	click("scan_retain_capture")
	click("scan_start")
	wait(strings.NewReplacer("{characters}", "3", "{pieces}", "0", "{arcs}", "0").Replace(labels["scan_finished"]))
	if got := <-attempts; got != (scannerlauncher.Options{Seconds: 35, RetainCapture: true}) {
		t.Fatalf("retry options: %+v", got)
	}
	if imported != 1 || tester.HasExactText(labels["scan_error_busy"]) || tester.HasExactText(labels["no_account_data"]) {
		t.Fatalf("retry did not replace the error with the new summary: %v", tester.Texts())
	}
}
