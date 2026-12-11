package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/desktopreport"
	"nte-optimizer/internal/locale"
)

func TestNativeCalculationLogLocalizesDisplayedDateAndCopiesOriginal(t *testing.T) {
	const startedAt = "2026-04-15T13:14:00Z"
	started, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		t.Fatal(err)
	}
	for lang, layout := range map[string]string{"fr": "02/01/2006 15:04", "en": "01/02/2006 3:04 PM"} {
		t.Run(lang, func(t *testing.T) {
			catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), lang)
			if err != nil {
				t.Fatal(err)
			}
			labels := catalog.UI
			report := desktopreport.Log{StartedAt: startedAt, Status: "error", Entries: []desktopreport.Entry{
				{Level: "ERROR", Stage: "calculation", Message: "Synthetic diagnostic"},
			}}
			tester := ui.NewTester(func() { optimizationLogButton(report, labels, lang) }, 800, 620)
			defer tester.Close()
			if err := tester.Click(labels["calculation_log"]); err != nil {
				t.Fatal(err)
			}
			if !tester.HasExactText(started.Local().Format(layout)) || !tester.HasExactText(labels["error"]) {
				t.Fatalf("date or status missing from the localized log: %v", tester.Texts())
			}
			if err := tester.Click(labels["copy"]); err != nil {
				t.Fatal(err)
			}
			clipboard := tester.Clipboard()
			if !strings.HasPrefix(clipboard, labels["start"]+": "+startedAt+"\n") || !strings.Contains(clipboard, "[ERROR] [calculation] Synthetic diagnostic") {
				t.Fatalf("copied diagnostic changed format: %q", clipboard)
			}
		})
	}
}
