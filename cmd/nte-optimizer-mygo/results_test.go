package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/damage"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/target"
)

func TestNativeResultSelectsAndSavesTheDisplayedAlternative(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	character := decoded.Character{CharacterID: 1036, Name: "Test account character"}
	primary := nte.Module{LocalID: "primary", Geometry: "H_2", Level: 20}
	alternative := nte.Module{LocalID: "alternative", Geometry: "L_3_BR", Level: 20}
	primaryCartridge := nte.Cartridge{LocalID: "main-core", EquippedCharacterID: 10}
	alternativeCartridge := nte.Cartridge{LocalID: "other-core", EquippedCharacterID: 20}
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	fixture := struct {
		SchemaVersion int           `json:"schema_version"`
		Inventory     nte.Inventory `json:"inventory"`
		State         decoded.State `json:"state"`
	}{1, nte.Inventory{Modules: []nte.Module{primary, alternative}, Cartridges: []nte.Cartridge{primaryCartridge, alternativeCartridge}}, decoded.State{Characters: []decoded.Character{character, {CharacterID: 1004}}}}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(workspace, "account_snapshot.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	testGoal := func(value float64) target.GoalProgress {
		return target.GoalProgress{Goal: target.Goal{Label: "Test damage statistic", PropertyID: "TestDamage", Minimum: 350}, Current: value}
	}
	solutionFor := func(id string, score float64) optimizer.Solution {
		return optimizer.Solution{
			Score: 99, Ranking: &optimizer.RankingBreakdown{Score: score},
			Placements: []optimizer.Placement{{ModuleID: id, Cells: []optimizer.Point{{X: 0, Y: 0}}}},
		}
	}
	base := app.OptimizationResult{
		Cartridge: &primaryCartridge, CartridgeEquippedCharacterName: "First scanned owner",
		Character: &character, ProfileID: "zankou", Solution: solutionFor(primary.LocalID, 10),
		Modules: []app.OptimizationModule{{Module: primary}, {Module: alternative}},
		Goals:   []target.GoalProgress{testGoal(300)},
		Grid:    optimizer.GridDefinition{Width: 1, Height: 1, Playable: []optimizer.Point{{X: 0, Y: 0}}},
		Alternatives: []app.OptimizationAlternative{{
			Cartridge: &alternativeCartridge,
			Solution:  solutionFor(alternative.LocalID, 8), Modules: []app.OptimizationModule{{Module: alternative}},
			Goals: []target.GoalProgress{testGoal(400)}, Damage: &app.DamageAnalysis{Status: "atomic_preview", Groups: []app.DamageGroup{{ID: "preview", Name: "Alternative damage preview", BuildDamage: 700}}},
		}},
	}
	p := prototype{catalog: catalog, lang: "en"}
	var rule moduleRule
	var id string
	var attempts int
	tester := ui.NewTester(func() {
		p.results(outcome{result: base, elapsed: time.Second}, message.NewPrinter(language.English), buildResultActions{
			characters: []app.WorkspaceCharacter{{CharacterID: 20, Name: "Second scanned owner"}},
			rules:      ui.NewSignalFunc(map[string]moduleRule{}, nil),
			toggle:     func(item string, value moduleRule) { id, rule = item, value },
			save: func(result app.OptimizationResult) error {
				attempts++
				if attempts == 1 {
					return errors.New("test save failure")
				}
				_, err := app.SaveOptimizationResult(root, result)
				return err
			},
		})
	}, 1050, 1210)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	checkEquipmentCount := func(want string) {
		t.Helper()
		equipment, ok := tester.AccessByRole(ui.RoleTab, labels["tab_equipment"])
		if !ok || equipment.Description != want || !tester.HasExactText(want) {
			t.Fatalf("equipment tab count = %+v, want %s", equipment, want)
		}
	}
	checkEquipmentCount("3")
	click(labels["tab_equipment"])
	if !tester.HasExactText("First scanned owner") {
		t.Fatal("missing primary cartridge owner")
	}
	click(labels["compare_builds"])
	click("#02")
	checkEquipmentCount("2")
	if !tester.HasExactText("Second scanned owner") || tester.HasExactText("First scanned owner") {
		t.Fatal("alternative cartridge kept the primary owner")
	}
	click(labels["tab_stats"])
	if !tester.HasExactText("400") {
		t.Fatalf("alternative stats were not shown: %v", tester.Texts())
	}
	click(labels["tab_damage"])
	if !tester.HasExactText("Alternative damage preview") {
		t.Fatalf("alternative damage was not shown: %v", tester.Texts())
	}
	click(labels["tab_equipment"])
	click(labels["lock"] + " · Module 1")
	if id != "alternative" || rule != modulePinned {
		t.Fatalf("wrong module lock: %s (%d)", id, rule)
	}
	click(labels["exclude"] + " · Module 1")
	if id != "alternative" || rule != moduleExcluded {
		t.Fatalf("wrong module exclusion: %s (%d)", id, rule)
	}
	save := strings.ReplaceAll(labels["save_local_build"], "{number}", "2")
	click(save)
	if _, ok := tester.AccessByRole(ui.RoleStatus, strings.ReplaceAll(labels["save_local_build_error"], "{number}", "2")); !ok {
		t.Fatal("missing save failure")
	}
	click(save)
	if attempts != 2 || !tester.HasExactText(strings.ReplaceAll(labels["save_local_build_success"], "{number}", "2")) {
		t.Fatal("save retry did not confirm success")
	}
	saved, err := app.SavedOptimizationResult(root, character.CharacterID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.CartridgeEquippedCharacterName == "First scanned owner" {
		t.Fatal("saved alternative retained the primary cartridge owner")
	}
	if buildScore(*saved) != 8 || saved.Modules[0].Module.LocalID != "alternative" || saved.Goals[0].Current != 400 || saved.Damage.Groups[0].BuildDamage != 700 {
		t.Fatalf("alternate result was not saved intact: %+v", saved)
	}

	service := app.NewOptimizerService(filepath.Join("..", "..", "data"))
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	var first, second app.ProfileSummary
	for _, profile := range profiles {
		if profile.ID == "zankou" {
			first = profile
		} else if second.ID == "" {
			second = profile
		}
	}
	if first.ID == "" || second.ID == "" {
		t.Fatal("the test requires two profile definitions")
	}
	second.CharacterID = first.CharacterID
	second.Name = "Alternative test profile"
	profiles = []app.ProfileSummary{first, second}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	desktop := prototype{service: service, profiles: profiles, workspace: root, catalog: catalog, lang: "en", ctx: ctx, workers: &workers}
	reopened := ui.NewTester(func() {
		desktop.desktopLanguage(ui.NewSignal("characters"), ui.NewSignal(0), ui.NewSignal(0), newImportModel(app.AccountImportSummary{}), func(string) {})
	}, 1250, 1300)
	defer reopened.Close()
	if err := reopened.Click(labels["view_build"]); err != nil {
		t.Fatalf("%v: %v", err, reopened.Texts())
	}
	if !reopened.HasExactText("400") || !reopened.HasExactText("8.00") {
		t.Fatalf("the saved alternative and its ranking score were not restored: %v", reopened.Texts())
	}
	if err := reopened.Click(labels["tab_damage"]); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Click(strings.ReplaceAll(labels["save_local_build"], "{number}", "1")); err != nil {
		t.Fatal(err)
	}
	reopened.Frame()
	if !reopened.HasExactText("Alternative damage preview") || !reopened.HasExactText(strings.ReplaceAll(labels["save_local_build_success"], "{number}", "1")) {
		t.Fatalf("saving replaced the open result or lost its confirmation: %v", reopened.Texts())
	}
	if err := reopened.Click(labels["tab_equipment"]); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Click(labels["lock"] + " · Module 1"); err != nil {
		t.Fatalf("%v: %v", err, reopened.Texts())
	}
	if !reopened.HasExactText(labels["piece_constraints"]) || !reopened.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("locking a module did not keep the result and expose the constraint: %v", reopened.Texts())
	}
	chip := labels["remove_constraint"] + " · " + labels["locked_state"] + " · " + catalog.Geometries["L_3_BR"]
	if err := reopened.Click(chip); err != nil {
		t.Fatalf("%v: %v", err, reopened.Texts())
	}
	if reopened.HasExactText(labels["piece_constraints"]) || !reopened.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("removing the last constraint did not clear the panel and keep the result: %v", reopened.Texts())
	}
	if err := reopened.Click(labels["exclude"] + " · Module 1"); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Click(labels["clear_all"]); err != nil {
		t.Fatal(err)
	}
	if reopened.HasExactText(labels["piece_constraints"]) || !reopened.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("clearing all constraints did not keep the result: %v", reopened.Texts())
	}
	for _, label := range []string{labels["lock"] + " · Module 1", labels["configuration"], labels["profile"], second.Name} {
		if err := reopened.Click(label); err != nil {
			t.Fatalf("%v: %v", err, reopened.Texts())
		}
	}
	if !reopened.HasExactText(labels["piece_constraints"]) || reopened.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("switching profiles did not keep the module constraint and clear the previous result: %v", reopened.Texts())
	}
	for _, label := range []string{labels["nav_modules"], labels["nav_builds"]} {
		if err := reopened.Click(label); err != nil {
			t.Fatalf("%v: %v", err, reopened.Texts())
		}
	}
	if !reopened.HasExactText(labels["piece_constraints"]) {
		t.Fatal("visiting the inventory cleared the module constraint")
	}
	for _, label := range []string{labels["nav_characters"], "Lacrimosa", labels["nav_builds"]} {
		if err := reopened.Click(label); err != nil {
			t.Fatalf("%v: %v", err, reopened.Texts())
		}
	}
	if reopened.HasExactText(labels["piece_constraints"]) || !reopened.HasExactText(labels["no_profile"]) {
		t.Fatalf("switching characters did not clear the constraint or select the new character: %v", reopened.Texts())
	}
	for _, label := range []string{labels["nav_characters"], labels["view_build"], labels["tab_equipment"]} {
		if err := reopened.Click(label); err != nil {
			t.Fatalf("%v: %v", err, reopened.Texts())
		}
	}
	if reopened.HasExactText(labels["piece_constraints"]) {
		t.Fatal("returning to the previous character restored a cleared constraint")
	}
}

func TestRankBuildsDeduplicatesAndUsesRankingScore(t *testing.T) {
	base := app.OptimizationResult{
		Solution: optimizer.Solution{Score: 900, Ranking: &optimizer.RankingBreakdown{Score: 1}},
		Modules:  []app.OptimizationModule{{Module: nte.Module{LocalID: "b"}}, {Module: nte.Module{LocalID: "a"}}},
		Alternatives: []app.OptimizationAlternative{
			{Solution: optimizer.Solution{Score: 1000, Ranking: &optimizer.RankingBreakdown{Score: 3}}, Modules: []app.OptimizationModule{{Module: nte.Module{LocalID: "a"}}, {Module: nte.Module{LocalID: "b"}}}},
			{Solution: optimizer.Solution{Score: 5, Ranking: &optimizer.RankingBreakdown{Score: 2}}, Modules: []app.OptimizationModule{{Module: nte.Module{LocalID: "c"}}}},
		},
	}
	rows := rankBuilds(base)
	if len(rows) != 2 || buildScore(rows[0].result) != 2 || buildScore(rows[1].result) != 1 || rows[1].rank != 2 {
		t.Fatalf("wrong ranking: %+v", rows)
	}
}

func TestAverageDamageGainSkipsUnresolvedMutuallyExclusiveActions(t *testing.T) {
	analysis := app.DamageAnalysis{Groups: []app.DamageGroup{
		{CurrentDamage: 50, BuildDamage: 55},
		{Category: "dot", CurrentMaxTick: 200, BuildMaxTick: 240},
		{CurrentDamage: 100, BuildDamage: 1000, ActionCondition: &damage.ActionCondition{ExclusiveGroup: "mutual"}},
		{CurrentDamage: 100, BuildDamage: 2000, ActionCondition: &damage.ActionCondition{ExclusiveGroup: "mutual", BuffActive: true}},
		{CurrentDamage: 0, BuildDamage: 500},
	}}
	gain, ok := averageDamageGain(&analysis)
	if !ok || math.Abs(gain-.15) > 1e-10 {
		t.Fatalf("unexpected average %v (%v)", gain, ok)
	}
}

func TestNativeRankingSortKeepsTheSelectedBuild(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	first := rankedBuild{rank: 1, gain: .12345, hasGain: true}
	second := rankedBuild{rank: 2, gain: -.1, hasGain: true}
	third := rankedBuild{rank: 3}
	p := prototype{catalog: catalog, lang: "en"}
	selected := ui.NewSignal(2)
	tester := ui.NewTester(func() {
		p.rankingTable([]rankedBuild{third, second, first}, []string{"AverageDamageGain"}, selected, message.NewPrinter(language.English))
	}, 900, 400)
	defer tester.Close()
	if !tester.HasExactText(catalog.UI["ranking_damage_context"]) {
		t.Fatalf("ranking or damage comparison context missing: %v", tester.Texts())
	}
	assertOrder := func(expected []string) {
		t.Helper()
		var actual []string
		for _, label := range tester.Texts() {
			if strings.HasPrefix(label, "#") {
				actual = append(actual, label)
			}
		}
		if strings.Join(actual, ",") != strings.Join(expected, ",") {
			t.Fatalf("ranks = %v, want %v", actual, expected)
		}
		if selected.Peek() != 2 {
			t.Fatalf("selection changed to %d", selected.Peek())
		}
		name := strings.ReplaceAll(catalog.UI["build_number"], "{number}", "2")
		if row, ok := tester.AccessByRole(ui.RoleRow, name); !ok || !row.Selected {
			t.Fatalf("sorting lost the selected row: %+v", row)
		}
	}
	header := catalog.UI["average_damage_gain"]
	column, ok := tester.AccessByRole(ui.RoleColumnHeader, header)
	if !ok || column.Description != catalog.UI["average_damage_gain_detail"] {
		t.Fatalf("damage gain header lacked its calculation description: %+v", column)
	}
	rowName := strings.ReplaceAll(catalog.UI["build_number"], "{number}", "2")
	if row, ok := tester.AccessByRole(ui.RoleRow, rowName); !ok || !row.Selected {
		t.Fatalf("selected build row was not identifiable: %+v", row)
	}
	if err := tester.Focus(header); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	assertOrder([]string{"#01", "#02", "#03"})
	if !tester.HasExactText("+12.35%") {
		t.Fatalf("precision or sign missing in gain column: %v", tester.Texts())
	}
	if err := tester.Click(header); err != nil {
		t.Fatal(err)
	}
	assertOrder([]string{"#02", "#01", "#03"})
	if err := tester.Click(catalog.UI["basic_damage"]); err != nil {
		t.Fatal(err)
	}
	assertOrder([]string{"#01", "#02", "#03"})
}

func TestNativeResultRankingLimitsDisplayAndSelectsTheLastVisibleBuild(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{catalog: catalog, lang: "en"}
	build := app.OptimizationResult{
		Character: &decoded.Character{CharacterID: 1036, Name: "Ranking fixture"},
		Solution:  optimizer.Solution{Ranking: &optimizer.RankingBreakdown{Score: 2000}},
		Modules:   []app.OptimizationModule{{Module: nte.Module{LocalID: "module-001"}}},
	}
	for i := 2; i <= 120; i++ {
		build.Alternatives = append(build.Alternatives, app.OptimizationAlternative{
			Solution: optimizer.Solution{Ranking: &optimizer.RankingBreakdown{Score: float64(2001 - i)}},
			Modules:  []app.OptimizationModule{{Module: nte.Module{LocalID: fmt.Sprintf("module-%03d", i)}}},
		})
	}
	var saved string
	tester := ui.NewTester(func() {
		p.results(outcome{result: build, elapsed: time.Second}, message.NewPrinter(language.English), buildResultActions{
			save: func(result app.OptimizationResult) error {
				saved = result.Modules[0].Module.LocalID
				return nil
			},
		})
	}, 1100, 900)
	defer tester.Close()
	labels := catalog.UI
	if err := tester.Click(labels["compare_builds"]); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tester.Scroll(ui.Point{X: 400, Y: 200}, 0, 4500)
		for range 10 {
			tester.Frame()
		}
	}
	if err := tester.Click("#100"); err != nil {
		t.Fatal(err)
	}
	if tester.HasExactText("#101") || !tester.HasExactText(strings.ReplaceAll(labels["selected_build_rank"], "{number}", "100")) {
		t.Fatalf("the result list did not honor the display limit: %v", tester.Texts())
	}
	if err := tester.Click(strings.ReplaceAll(labels["save_local_build"], "{number}", "100")); err != nil {
		t.Fatal(err)
	}
	if saved != "module-100" {
		t.Fatalf("selected row saved %q", saved)
	}
}
