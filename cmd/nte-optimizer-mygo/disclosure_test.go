package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSectionDisclosureShowsItsStateWithoutMovingTheHeader(t *testing.T) {
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		open := ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			section := sectionDisclosure(open, "Configuration", func() string { return "2 active options" })
			section.Panel(func(ui.Element) { ui.Text("Section content") })
		})
	}, 420, 230)
	defer tester.Close()

	header := func(expanded bool) ui.Rect {
		t.Helper()
		item, ok := tester.AccessByRole(ui.RoleDisclosure, "Configuration")
		if !ok || !item.Focusable || item.Expanded != expanded || tester.HasExactText("Section content") != expanded {
			t.Fatalf("incorrect disclosure state: %+v", item)
		}
		return item.Bounds
	}
	closed := header(false)
	snapshotLayout(t, tester, "disclosure-closed.png")
	if err := tester.Focus("Configuration"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeySpace)
	if open := header(true); open != closed {
		t.Fatalf("opening moved the disclosure: %v -> %v", closed, open)
	}
	snapshotLayout(t, tester, "disclosure-open.png")
	tester.Key(0, ui.KeyEnter)
	header(false)
}
