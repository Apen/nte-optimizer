package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/scanlog"
	"nte-optimizer/internal/target"
)

func TestDesktopNavigationAndConfigurationAtBothWidths(t *testing.T) {
	dataDir := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(dataDir, "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	service := app.NewOptimizerService(dataDir)
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../internal/testdata/optimizer/native_demo_inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	var equipment nte.Inventory
	if err = json.Unmarshal(raw, &equipment); err != nil {
		t.Fatal(err)
	}
	equipment.Modules[0].EquippedCharacterID = 1036
	equipment.Cartridges[0].EquippedCharacterID = 1036
	attack, crit := 1748.25, .73
	pukaRank := uint32(5)
	snapshot := struct {
		SchemaVersion int           `json:"schema_version"`
		Inventory     nte.Inventory `json:"inventory"`
		State         decoded.State `json:"state"`
	}{1, equipment, decoded.State{
		ImportedAt:        time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC),
		SourceGeneratedAt: time.Date(2026, 9, 23, 9, 59, 0, 0, time.UTC),
		Characters: []decoded.Character{
			{CharacterID: 1036, Name: "Zankou", Level: 70, BreakthroughLevel: 5, Stats: decoded.CharacterStats{MaxHP: 23471, Attack: &attack, CritRate: &crit}},
			{CharacterID: 1004, Name: "Lacrimosa", Level: 65, BreakthroughLevel: 4},
			{CharacterID: 1057, Name: "Akane Rin", Level: 65, BreakthroughLevel: 4},
		},
		Weapons: []decoded.Weapon{
			{ID: decoded.NetID{Slot: 1, Serial: 1}, ForkID: "fork_DemonBlade", Level: 50, Breakthrough: 1, Star: 1, Quality: "orange", EquippedCharacterID: 1036},
		},
		Resources: []decoded.Resource{
			{ID: decoded.NetID{Slot: 2, Serial: 1}, ItemID: "Annulith", Quantity: 1200},
			{ID: decoded.NetID{Slot: 2, Serial: 2}, ItemID: "BattleRaceCoin", Quantity: 250},
		},
		FurnitureLevels:  []nte.FurnitureLevel{{ProgressionID: "SF_0011", Level: 2}, {ProgressionID: "SF_0012", Level: 6}},
		PukaTrainingRank: &pukaRank,
	}}
	stateDir := t.TempDir()
	workspaceDir := filepath.Join(stateDir, "workspace")
	if err = os.Mkdir(workspaceDir, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(workspaceDir, "account_snapshot.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	events := []scanlog.Event{
		{Time: "2026-09-23T09:59:15Z", Stage: "scan", Status: "started", Counts: map[string]int{"duration_seconds": 35}},
		{Time: "2026-09-23T10:00:00Z", Stage: "import", Status: "complete", Counts: map[string]int{"characters": 3}},
	}
	logPath := scanlog.Path(stateDir)
	if err := os.WriteFile(logPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if err := scanlog.AppendEvent(logPath, event); err != nil {
			t.Fatal(err)
		}
	}
	if output := os.Getenv("NTE_MYGO_TEST_SCREENSHOTS"); output != "" {
		workspace, err := app.LoadBuildWorkspace(stateDir, dataDir, "en")
		if err != nil {
			t.Fatal(err)
		}
		gear, err := app.LoadEquipmentCatalog(stateDir, dataDir, "en")
		if err != nil {
			t.Fatal(err)
		}
		buffs, err := app.LoadAccountBuffPage(stateDir, dataDir, "en")
		if err != nil {
			t.Fatal(err)
		}
		character, err := app.LoadCharacterGameState(stateDir, dataDir, 1036, "en")
		if err != nil {
			t.Fatal(err)
		}
		summary, err := app.LoadAccountImportSummary(stateDir)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(struct {
			Workspace    app.BuildWorkspace
			Catalog      app.EquipmentCatalog
			Buffs        app.AccountBuffPage
			Character    app.CharacterGameState
			Presentation locale.PresentationCatalog
			Import       app.AccountImportSummary
			ScanLog      []scanlog.Event
		}{workspace, gear, buffs, character, catalog, summary, events})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(output, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(output, "reference-data.json"), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: stateDir, ctx: ctx, workers: &workers}
	tester := ui.NewTester(p.desktop, 1180, 760)
	defer tester.Close()

	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	present := func(label string) {
		t.Helper()
		if !tester.HasExactText(label) {
			t.Fatalf("missing %q: %v", label, tester.Texts())
		}
	}
	present(labels["build_planner"])
	present("3")
	present("Zankou")
	snapshotLayout(t, tester, "characters-wide.png")
	click(labels["nav_builds"])
	present(labels["configuration"])
	present("Lacrimosa — Diabolos")
	click(labels["configuration"])
	if _, ok := tester.Find(labels["search_method"]); !ok {
		t.Fatal("closing configuration hid the quick search controls")
	}
	click(labels["configuration"])
	present(labels["find_best_build"])
	snapshotLayout(t, tester, "configuration-wide.png")

	tester.Resize(900, 600)
	if _, ok := tester.AccessByRole(ui.RoleButton, labels["nav_modules"]); ok {
		t.Fatal("compact navigation exposed all inventory links")
	}
	present(labels["configuration"])
	if _, ok := tester.AccessByRole(ui.RoleNavigation, labels["build_planner"]); !ok {
		t.Fatal("compact navigation lacked a named landmark")
	}
	assertCurrentPage := func(key string) {
		t.Helper()
		for _, route := range []string{"characters", "builds"} {
			item, ok := tester.AccessByRole(ui.RoleButton, labels["nav_"+route])
			if !ok || (item.Current == ui.CurrentPage) != (route == key) || item.Offscreen {
				t.Fatalf("incorrect navigation state for %s on %s: %+v", route, key, item)
			}
		}
	}
	assertCurrentPage("builds")
	snapshotLayout(t, tester, "configuration-compact.png")
	click(labels["nav_inventory"])
	click(labels["nav_modules"])
	present(labels["count_modules"])
	snapshotLayout(t, tester, "modules-compact.png")
	click(labels["nav_account"])
	click(labels["nav_import"])
	present(labels["scan_title"])
	click(labels["nav_characters"])
	assertCurrentPage("characters")
	present("Lacrimosa")
	tester.Resize(1180, 760)
	present(labels["build_planner"])
	present("Lacrimosa")
	tester.Resize(1180, 760)
	click(labels["nav_import"])
	present(labels["latest_import"])
	tester.Advance(time.Second)
	present(labels["scan_log_title"])
	snapshotLayout(t, tester, "import-wide.png")
	tester.Resize(1440, 900)
	snapshotLayout(t, tester, "import-two-columns.png")
	tester.Resize(1180, 760)
	for _, page := range []struct {
		key, heading string
	}{
		{"cartridges", "count_cartridges"},
		{"modules", "count_modules"},
		{"arcs", "Ravenous Blade"},
		{"resources", "1,200"},
		{"account_buffs", "Rank 5"},
	} {
		click(labels["nav_"+page.key])
		present(firstLabel(labels[page.heading], page.heading))
		name := page.key + ".png"
		snapshotLayout(t, tester, "wide-"+name)
		tester.Resize(900, 600)
		present(firstLabel(labels[page.heading], page.heading))
		snapshotLayout(t, tester, "compact-"+name)
		tester.Resize(1180, 760)
	}
	click(labels["nav_characters"])
	click(labels["game_state"] + " · Zankou")
	deadline := time.Now().Add(time.Second * 4)
	for !tester.HasExactText("1,748") && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(time.Millisecond * 5)
	}
	for _, label := range []string{"1,748", "Ravenous Blade", "Diabolos", catalog.Stats["AtkUp"], "3.0 %", labels["equipped_modules"]} {
		present(label)
	}
	snapshotLayout(t, tester, "character-state-wide.png")
	tester.Resize(900, 600)
	present("1,748")
	snapshotLayout(t, tester, "character-state-compact.png")
	click(labels["back_characters"])
	present("Zankou")
	if output := os.Getenv("NTE_MYGO_TEST_SCREENSHOTS"); output != "" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		profileIndex := slices.IndexFunc(profiles, func(profile app.ProfileSummary) bool { return profile.CharacterID == 1036 })
		if profileIndex < 0 {
			t.Fatal("Zankou has no profile for the visual comparison")
		}
		profile := profiles[profileIndex]
		preset, err := service.Target(profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		gear, err := app.LoadEquipmentCatalog(stateDir, dataDir, "en")
		if err != nil {
			t.Fatal(err)
		}
		draft := makeStrategyDraft(profile, preset, nil, gear, catalog)
		weights, goals := draft.request()
		weights.SimulateCartridgeMainStats = true
		service.WeightOverrides = &weights
		result, err := service.OptimizeFlexibleProjectWithArc(ctx, stateDir, profile.ID, true, "en", "fast", goals, "fork_DemonBlade")
		if err != nil {
			t.Fatal(err)
		}
		if result.Damage == nil || result.Damage.Status == "unavailable" {
			t.Fatal("the visual comparison requires a build with calculated damage")
		}
		if _, err := app.SaveOptimizationResult(stateDir, result); err != nil {
			t.Fatal(err)
		}
		workspace, err := app.LoadBuildWorkspace(stateDir, dataDir, "en")
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(struct {
			Workspace app.BuildWorkspace
			Result    app.OptimizationResult
			Profiles  []app.ProfileSummary
			Target    target.BuildTarget
		}{workspace, result, profiles, preset})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(output, "build-reference-data.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		tester.Resize(1180, 760)
		click(labels["create_build"] + " · Zankou")
		present(labels["tab_damage"])
		anchor := strings.ReplaceAll(labels["selected_build_rank"], "{number}", "01")
		frameSummary := func() {
			t.Helper()
			heading, ok := tester.Find(anchor)
			if !ok {
				t.Fatalf("missing build summary anchor: %v", tester.Texts())
			}
			tester.Scroll(ui.Point{X: 1152, Y: 540}, 0, heading.Y-44)
			for range 8 {
				tester.Frame()
			}
			heading, ok = tester.Find(anchor)
			if !ok || heading.Y < 0 || heading.Y > 480 {
				t.Fatalf("the build summary was not visible above the fold: %+v", heading)
			}
		}
		for _, tab := range []string{"stats", "damage", "buffs", "rotation", "equipment"} {
			frameSummary()
			click(labels["tab_"+tab])
			frameSummary()
			snapshotLayout(t, tester, "build-"+tab+"-wide.png")
		}
	}
}

func snapshotLayout(t *testing.T, tester *ui.Tester, name string) {
	t.Helper()
	output := os.Getenv("NTE_MYGO_TEST_SCREENSHOTS")
	if output == "" {
		return
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(output, name))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(file, tester.Image())
	closeErr := file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}

func TestNativeNavigationIconsParse(t *testing.T) {
	for _, page := range []string{"characters", "builds", "account-buffs", "cartridges", "modules", "arcs", "resources", "import"} {
		icon, err := navigationIcon(page)
		if err != nil || icon == nil {
			t.Errorf("%s icon: %v", page, err)
		}
	}
}

func TestNativeNarrowNavigationGroupsDestinations(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{service: app.NewOptimizerService(data), catalog: catalog, lang: "fr", workspace: t.TempDir()}
	page := ui.NewSignal("characters")
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.navigation(page, ui.NewSignalFunc([]app.WorkspaceCharacter(nil), nil), func() *app.EquipmentCatalog { return nil }, newImportModel(app.AccountImportSummary{}), func(string) {}, true, true)
	}, 670, 620)
	defer tester.Close()
	labels := catalog.UI
	navBounds := func(key string) ui.Rect {
		t.Helper()
		item, ok := tester.AccessByRole(ui.RoleButton, labels["nav_"+key])
		if !ok || item.Offscreen || item.Bounds.X+item.Bounds.W > 670 {
			t.Fatalf("destination %q is not visible: %+v", key, item)
		}
		return item.Bounds
	}
	if a, b, c := navBounds("characters"), navBounds("builds"), navBounds("account"); a.Y != b.Y || c.Y >= b.Y+b.H {
		t.Fatalf("expected the primary destinations and groups in one row: %v %v %v", a, b, c)
	}
	destinations := []struct{ key, route, group string }{
		{"characters", "characters", ""}, {"builds", "builds", ""}, {"account_buffs", "account-buffs", "account"},
		{"cartridges", "cartridges", "inventory"}, {"modules", "modules", "inventory"}, {"arcs", "arcs", "inventory"},
		{"resources", "resources", "inventory"}, {"import", "import", "account"},
	}
	for _, destination := range destinations {
		if destination.group != "" {
			groupLabel := labels["nav_"+destination.group]
			if err := tester.Focus(groupLabel); err != nil {
				t.Fatal(err)
			}
			tester.Key(0, ui.KeyEnter)
		}
		navBounds(destination.key)
		label := labels["nav_"+destination.key]
		if err := tester.Focus(label); err != nil {
			t.Fatal(err)
		}
		tester.Key(0, ui.KeyEnter)
		item, ok := tester.AccessByRole(ui.RoleButton, label)
		if page.Peek() != destination.route || destination.group == "" && (!ok || item.Current != ui.CurrentPage) || destination.group != "" && ok {
			t.Fatalf("keyboard did not select %q: current %q, item %+v", destination.route, page.Peek(), item)
		}
	}
	snapshotLayout(t, tester, "navigation-narrow-fr.png")
}
