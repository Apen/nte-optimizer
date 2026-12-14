package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
)

func TestNativeWorkspaceScreenshots(t *testing.T) {
	state := os.Getenv("NTE_MYGO_SCREENSHOT_WORKSPACE")
	if state == "" || os.Getenv("NTE_MYGO_TEST_SCREENSHOTS") == "" {
		t.Skip("requires a workspace copy and screenshot output")
	}
	data := filepath.Join("..", "..", "data")
	local, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	service := app.NewOptimizerService(data)
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := app.LoadBuildWorkspace(state, data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Characters) == 0 {
		t.Fatal("empty workspace")
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, catalog: local, lang: "fr", workspace: state, ctx: ctx, workers: &workers}
	tester := ui.NewTester(p.desktop, 1440, 900)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Advance(time.Second)
	}
	shot := func(slug string) {
		t.Helper()
		tester.MoveTo(ui.Point{X: 2, Y: 2})
		tester.Advance(time.Second)
		tester.MoveTo(ui.Point{X: 2, Y: 2})
		tester.Advance(time.Second)
		snapshotLayout(t, tester, "mygo-"+slug+".png")
	}
	shot("characters")
	for _, page := range []string{"modules", "cartridges", "arcs", "resources", "account_buffs", "import", "builds"} {
		click(local.UI["nav_"+page])
		if page == "builds" {
			click(local.UI["configuration"])
			click(local.UI["build_simulations"])
			deadline := time.Now().Add(4 * time.Second)
			for !tester.HasExactText(local.UI["arc_progression"]) && time.Now().Before(deadline) {
				tester.Frame()
				time.Sleep(10 * time.Millisecond)
			}
		}
		shot(page)
	}
	click(local.UI["nav_characters"])
	character := workspace.Characters[0]
	click(local.UI["game_state"] + " · " + character.Name)
	deadline := time.Now().Add(4 * time.Second)
	for !tester.HasExactText(local.UI["equipped_modules"]) && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	shot("character-state")
	tester.Resize(1712, 1350)
	for range 4 {
		heading, ok := tester.Find(local.UI["equipped_modules"])
		if ok && heading.Y > 0 && heading.Y < 465 {
			break
		}
		tester.Scroll(ui.Point{X: 1690, Y: 925}, 0, 410)
		tester.Advance(time.Second)
	}
	shot("character-state-modules")
	tester.Resize(1440, 900)
	click(local.UI["nav_characters"])
	for _, candidate := range workspace.Characters {
		if candidate.Build == nil {
			continue
		}
		click(local.UI["view_build"] + " · " + candidate.Name)
		if !tester.HasExactText(local.UI["tab_damage"]) {
			t.Fatal("saved build results were not rendered")
		}
		shot("build-results")
		for _, tab := range []string{"stats", "damage", "buffs", "rotation", "equipment"} {
			marker, ok := tester.Find(local.UI["tab_"+tab])
			if ok && marker.Y > 320 {
				tester.Scroll(ui.Point{X: 1425, Y: 670}, 0, marker.Y-270)
				tester.Advance(time.Second)
			}
			if err := tester.Click(local.UI["tab_"+tab]); err != nil {
				t.Errorf("%s: %v", tab, err)
				continue
			}
			tester.Advance(time.Second)
			shot("build-" + tab)
			if tab == "equipment" {
				for range 6 {
					heading, ok := tester.Find(local.UI["modules_to_equip"])
					if ok && heading.Y < 180 {
						break
					}
					tester.Scroll(ui.Point{X: 1425, Y: 670}, 0, 340)
					tester.Advance(time.Second)
				}
				shot("build-equipment-modules")
			}
		}
		break
	}
}
