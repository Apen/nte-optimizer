package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/updatecheck"
)

func TestNativeLanguageKeepsCurrentPage(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	fr, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	en, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	snapshot := []byte(`{"schema_version":1,"inventory":{},"state":{"resources":[{"name":"Test resource","itemId":"migration-test-resource","quantity":1200}]}}`)
	if err := os.WriteFile(filepath.Join(workspace, "account_snapshot.json"), snapshot, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: app.NewOptimizerService(data), catalog: fr, lang: "fr", workspace: root, ctx: ctx, workers: &workers}
	tester := ui.NewTester(p.desktop, 1050, 760)
	defer tester.Close()
	if err := tester.Click(fr.UI["nav_account_buffs"]); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(fr.UI["language"]); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(fr.UI["language_en"]); err != nil {
		t.Fatal(err)
	}
	if !tester.HasExactText(en.UI["account_furniture"]) {
		t.Fatalf("current page was not translated: %v", tester.Texts())
	}
	if err := tester.Click(en.UI["nav_resources"]); err != nil {
		t.Fatal(err)
	}
	if !tester.HasExactText("Test resource") || !tester.HasExactText("1,200") {
		t.Fatalf("imported resources were not loaded in the new locale: %v", tester.Texts())
	}
	stored, err := os.ReadFile(filepath.Join(root, "mygo-language"))
	if err != nil || string(stored) != "en" {
		t.Fatalf("stored language %q: %v", stored, err)
	}
	if got := startupLanguage(root, ""); got != "en" {
		t.Fatalf("relaunch language = %q, want en", got)
	}
	if got := startupLanguage(root, "fr-FR"); got != "fr" {
		t.Fatalf("explicit launch language = %q, want fr", got)
	}
	tester.Resize(670, 650)
	tester.Frame()
	if err := tester.Click(en.UI["nav_account"]); err != nil {
		t.Fatal(err)
	}
	selector, ok := tester.AccessByRole(ui.RolePopUpButton, en.UI["language"])
	if !ok || selector.Offscreen {
		t.Fatalf("the compact selector is unavailable: %+v", selector)
	}
	tester.ClickAt(selector.Bounds.Center())
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	if got := startupLanguage(root, ""); got != "fr" || !tester.HasExactText("Test resource") {
		t.Fatalf("the compact selector did not keep the current page and save French: %v", tester.Texts())
	}
}

func TestNativeUpdateDialogDownloadAndDismiss(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	tUI := catalog.UI
	const download = "https://github.com/Apen/nte-optimizer/releases/download/v2.0.0/nte-optimizer-windows.zip"
	var opened string
	var status *ui.Signal[*updatecheck.Result]
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		status = ui.NewSignal(&updatecheck.Result{Available: true, CurrentVersion: "v1.0.0", LatestVersion: "v2.0.0", DownloadURL: download})
		updateDialog(status, tUI, func(url string) { opened = url })
	}, 950, 720)
	defer tester.Close()
	snapshotLayout(t, tester, "mygo-update.png")
	if err := tester.Click(tUI["update_download"]); err != nil {
		t.Fatal(err)
	}
	if opened != download {
		t.Fatalf("opened %q", opened)
	}
	if err := tester.Click(tUI["update_later"]); err != nil {
		t.Fatal(err)
	}
	if tester.HasExactText(tUI["update_available_title"]) {
		t.Fatal("dialog was not dismissed")
	}
	opened = ""
	status.Set(&updatecheck.Result{Available: true, CurrentVersion: "v1.0.0", LatestVersion: "v2.0.0", DownloadURL: "https://github.com/Apen/nte-optimizer/releases/download/v2.0.0/nte-optimizer-mygo-windows.zip"})
	tester.Frame()
	button, ok := tester.AccessByRole(ui.RoleButton, tUI["update_download"])
	if !ok || !button.Disabled || opened != "" {
		t.Fatalf("the old Windows archive was offered as a native update: %+v", button)
	}
	tester.Key(0, ui.KeyEscape)
	if status.Peek() != nil || tester.HasExactText(tUI["update_available_title"]) {
		t.Fatal("Escape did not dismiss the update without opening a download")
	}
}
