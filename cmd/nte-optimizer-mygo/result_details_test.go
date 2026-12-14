package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/scoring"
	"nte-optimizer/internal/target"
)

func TestNativeResultDialogsResolveEffectsAndShowWeightedContributions(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	catalog.StatSources = map[string]string{"set": "Set stat source", "set_conditional": "Conditional set stat source", "weapon": "Arc base stat source", "weapon_conditional": "Conditional Arc stat source", "weapon_permanent": "Permanent Arc stat source", "console_trait": "Console trait stat source"}
	catalog.ForkEffects = map[string]string{"demo_2": "Arc description: {0} for {1}s."}
	catalog.ForkEffectParameters = map[string][]decoded.ForkEffectParameter{"demo_2": {{Value: .16, IsPercent: true}, {Value: 15}}}
	catalog.SetEffects = map[string]string{"TestSet_2": "Resolved two-piece effect.", "TestSet_4": "Resolved four-piece effect."}
	catalog.ConsoleTraitEffects = map[string]string{"1036": "Localized console trait."}
	result := app.OptimizationResult{
		Character: &decoded.Character{CharacterID: 1036, Name: "Test character"},
		Weapon:    &decoded.Weapon{ForkID: "demo", Star: 2},
		Set:       app.OptimizationSet{ID: "TestSet", Name: "Test set"},
		Solution: optimizer.Solution{SetMatchedCount: 4, Ranking: &optimizer.RankingBreakdown{Score: 25.123456, Contributions: []optimizer.RankingContribution{
			{PropertyID: "CritBase", Value: .45, Target: .60, Importance: .8, Points: 2.53125},
			{PropertyID: "AtkFinal", Value: 1200, Target: 1000, Importance: .5, Points: 2.5, ScoreScale: 1000},
			{PropertyID: "HPMaxFinal", Value: 12, Target: 10000, Importance: .5, Points: .25, Source: "sub", InputPropertyID: "HPMaxAdd"},
		}}, CartridgeScore: 2},
		CartridgeBreakdown: &scoring.Breakdown{Total: 2, Contributions: []scoring.Contribution{{PropertyID: "AtkAdd", Source: "main", EffectiveValue: 120, ReferenceValue: 60, Weight: 1, Score: 2, Capped: true}}},
		Stats: optimizer.StatSummary{Sources: map[string]map[string]float64{
			"set": {"AtkUp": .1}, "set_conditional": {"AtkUp": .2}, "weapon": {"AtkBase": 570}, "weapon_conditional": {"CritDamageBase": .6}, "weapon_permanent": {"CritBase": .16}, "console_trait": {"CritDamageBase": .64},
		}},
	}
	p := prototype{catalog: catalog, lang: "en"}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.results(outcome{result: result, elapsed: time.Second}, message.NewPrinter(language.English), buildResultActions{})
	}, 1110, 850)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	visible := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if !tester.HasExactText(label) {
				t.Errorf("missing %q: %v", label, tester.Texts())
			}
		}
	}
	click(labels["understand_result"])
	visible("Arc description: 16 % for 15s.", "Resolved two-piece effect.", "Resolved four-piece effect.", "Arc base stat source", "Localized console trait.")
	for _, title := range []string{"Set stat source", "Conditional set stat source", "Conditional Arc stat source", "Permanent Arc stat source"} {
		if tester.HasExactText(title) {
			t.Errorf("duplicate source %q", title)
		}
	}
	click(labels["mygo_close"])
	click(labels["why_score"])
	visible(labels["contribution"], labels["build_value"], labels["linked_weight"], labels["points"], "Why build #01 gets this score", "(75.00%⁴) × 0.80 × 10", "10 × 0.50 × 1,000.00 ÷ (1,000.00 + 1,000.00)")
	if tester.HasText("0.12%⁴") {
		t.Fatal("source contribution was presented as a ratio to the full target")
	}
	snapshotLayout(t, tester, "build-score-details.png")
	if !tester.HasText(labels["capped_value"]) || !tester.HasText("120 ÷ 60 × 1.00 = 2.0000") || !tester.HasText("25.123456") {
		t.Fatalf("missing contribution breakdown: %v", tester.Texts())
	}
}

func TestIncompleteEffectKeepsNumericSource(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.ForkEffects = map[string]string{"demo_1": "Some quantity: {0}."}
	catalog.ForkEffectParameters = nil
	catalog.StatSources = map[string]string{"weapon_permanent": "Keep numeric Arc source", "set": "Keep numeric set source"}
	catalog.SetEffects = map[string]string{"TestSet_2": "Keep the known two-piece description."}
	result := app.OptimizationResult{
		Weapon:   &decoded.Weapon{ForkID: "demo", Star: 1},
		Set:      app.OptimizationSet{ID: "TestSet", Name: "Test set"},
		Solution: optimizer.Solution{SetMatchedCount: 4},
		Stats:    optimizer.StatSummary{Sources: map[string]map[string]float64{"weapon_permanent": {"CritBase": .16}, "set": {"AtkUp": .1}}},
	}
	p := prototype{catalog: catalog, lang: "en"}
	tester := ui.NewTester(func() { p.advancedDetails(result, message.NewPrinter(language.English)) }, 1000, 800)
	defer tester.Close()
	for _, label := range []string{"Keep numeric Arc source", "Some quantity: ….", "Keep the known two-piece description.", catalog.UI["effect_values_unresolved"], catalog.StatSources["set"]} {
		if !tester.HasExactText(label) && label != "" {
			t.Errorf("missing %q in %v", label, tester.Texts())
		}
	}
}

func TestNativeSavedReservationsKeepHighestPriority(t *testing.T) {
	characters := []app.WorkspaceCharacter{
		{CharacterID: 3, Name: "Later", Priority: 3, Build: &app.BuildSummary{ModuleIDs: []string{"shared", "later", ""}, CartridgeID: "same"}},
		{CharacterID: 1, Name: "First", Priority: 1, Build: &app.BuildSummary{ModuleIDs: []string{"shared", "winner"}, CartridgeID: "same"}},
		{CharacterID: 2, Name: "No saved build", Priority: 2},
	}
	reserved := savedGearReservations(characters)
	if reserved.modules["shared"] != "First" || reserved.modules["later"] != "Later" || reserved.cartridges["same"] != "First" || len(reserved.modules) != 3 || characters[0].CharacterID != 3 {
		t.Fatalf("unwanted reservation or input mutation: %+v", reserved)
	}
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	result := app.OptimizationResult{
		Cartridge: &nte.Cartridge{LocalID: "same", SetName: "Test cartridge"},
		Modules: []app.OptimizationModule{
			{Module: nte.Module{LocalID: "shared", EquippedCharacterID: 2, SimulatedMainStatLevel: 20}},
			{Module: nte.Module{LocalID: "inactive", SubStats: []nte.Stat{{PropertyID: "CritBase", Value: .03, Percent: true}}}},
		},
	}
	p := prototype{catalog: catalog}
	tester := ui.NewTester(func() {
		p.resultEquipment(result, buildResultActions{characters: characters}, message.NewPrinter(language.English))
	}, 1000, 850)
	defer tester.Close()
	for _, label := range []string{"No saved build", "Simulated at Lv. 20 · Current level: 0", strings.ToUpper(catalog.UI["secondary_attributes_inactive"]), catalog.Stats["CritBase"], "3.0 %"} {
		if !tester.HasExactText(label) {
			t.Errorf("missing %q in %v", label, tester.Texts())
		}
	}
	var reservations, available int
	for _, label := range tester.Texts() {
		switch label {
		case "Reserved by First":
			reservations++
		case catalog.UI["available_state"]:
			available++
		}
	}
	if reservations != 2 || available != 1 {
		t.Fatalf("expected two reserved pieces and one available piece: %v", tester.Texts())
	}
	cards := makeInventoryPage("cartridges", app.EquipmentCatalog{
		Cartridges: []nte.Cartridge{{LocalID: "same"}, {LocalID: "unreserved"}},
	}, characters, catalog, nil, "en").cards
	if len(cards) != 2 || cards[0].owner != "" || cards[1].owner != catalog.UI["available_state"] {
		t.Fatalf("the inventory marked a reservation as available: %+v", cards)
	}
}

func TestNativeDamageTableShowsFullActionsAndPeriodicTicks(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{catalog: catalog, lang: "en"}
	analysis := &app.DamageAnalysis{Status: "atomic_preview", Groups: []app.DamageGroup{
		{ID: "burst", Name: "Burst action", Description: "Complete burst description", ActionType: "ultimate", Instances: 3, CurrentDamage: 100, BuildDamage: 125, BuildCrit: 250000, Buffed: &app.DamageBuffedValues{Current: 100, Build: 125, BuildCrit: 999999}},
		{ID: "scorch", Name: "Scorch ticks", Category: "dot", MaxStacks: 3, CurrentDamage: 900, BuildDamage: 1900, CurrentMaxTick: 60, BuildMaxTick: 90, BuildMaxCritTick: 180, Buffed: &app.DamageBuffedValues{Current: 72, Build: 108, BuildCrit: 160}},
	}}
	analysis.Enemy.Level = 80
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.resultDamage(analysis, message.NewPrinter(language.English))
	}, 1250, 620)
	defer tester.Close()
	for _, width := range []float32{580, 900, 1180, 1712} {
		tester.Resize(width, 620)
		for range 3 {
			tester.Frame()
		}
		gain, ok := tester.AccessByRole(ui.RoleColumnHeader, catalog.UI["average_gain"])
		if !ok || gain.Offscreen || gain.Bounds.X+gain.Bounds.W < width-32 {
			t.Fatalf("width %.0f: the gain column did not reach the right edge: %+v", width, gain)
		}
		build, ok := tester.AccessByRole(ui.RoleColumnHeader, catalog.UI["build_average"])
		if !ok || build.Offscreen || build.Bounds.X >= gain.Bounds.X {
			t.Fatalf("width %.0f: build damage column was clipped or out of order: %+v", width, build)
		}
	}
	snapshotLayout(t, tester, "damage-table-wide.png")
	tester.Resize(900, 600)
	for range 3 {
		tester.Frame()
	}
	snapshotLayout(t, tester, "damage-table-compact.png")
	labels := catalog.UI
	present := func(want ...string) {
		t.Helper()
		for _, label := range want {
			if !tester.HasExactText(label) {
				t.Errorf("missing %q in %v", label, tester.Texts())
			}
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	present(labels["skill_ultimate"], labels["damage_type_dot"], "60 (↑ 72)", "90 (↑ 108)", "+25%", "+50%")
	burst := strings.ReplaceAll(labels["damage_action_details"], "{action}", "Burst action")
	if err := tester.Focus(burst); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	present(labels["full_action"]+" · 3 "+labels["component_many"], "250,000 (↑ 999,999)", "Complete burst description")
	click(labels["mygo_close"])
	click(strings.ReplaceAll(labels["damage_action_details"], "{action}", "Scorch ticks"))
	present(labels["tick"]+" · 3 "+labels["stack_many"], labels["crit_fixed"]+" · "+labels["without_atk"], "180 (↓ 160)")
	cell, ok := tester.AccessNamed("180 · " + labels["with_all_buffs"] + " 160")
	if !ok || cell.Description != labels["with_all_buffs_help"] {
		t.Fatalf("buffed critical hit lacked an accessible description: %+v", cell)
	}
	click(labels["mygo_close"])
	click(labels["damage_calculation_notes"])
	present(labels["scorch_note"], labels["enemy_note"])
	for _, total := range []string{"900", "1,900"} {
		if tester.HasExactText(total) {
			t.Errorf("showed %q as the periodic tick", total)
		}
	}
}

func TestNativeStatsShowsSavedBuffValuesAndDistinguishesCaps(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	crit := target.Goal{PropertyID: "CritBase", Minimum: .50, Maximum: .60, Percent: true}
	attack := target.Goal{PropertyID: "AtkBase", Minimum: 100}
	health := target.Goal{PropertyID: "HPMaxBase", Minimum: 1000}
	result := app.OptimizationResult{
		Goals: []target.GoalProgress{
			{Goal: crit, Current: .70, Reached: true},
			{Goal: attack, Current: 130, Reached: true},
			{Goal: health, Current: 900},
		},
		CurrentGoals:            []target.GoalProgress{{Goal: health, Current: 950}, {Goal: crit, Current: .45}},
		ConditionalGoals:        []target.GoalProgress{{Goal: crit, Current: .90}},
		CurrentConditionalGoals: []target.GoalProgress{{Goal: crit, Current: .55}},
		Stats: optimizer.StatSummary{
			DerivedWithAllBuffs: map[string]float64{"AtkBase": 180, "HPMaxBase": 880},
			DerivedConditional:  map[string]float64{"AtkBase": 170},
		},
	}
	p := prototype{catalog: catalog, lang: "en"}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.resultStats(result, message.NewPrinter(language.English))
	}, 900, 380)
	defer tester.Close()
	for _, key := range []string{"stat_delta_game", "stat_delta_goal"} {
		column, ok := tester.AccessByRole(ui.RoleColumnHeader, catalog.UI[key])
		if !ok || column.Offscreen || column.Bounds.X+column.Bounds.W > 900 {
			t.Fatalf("comparison column %q was not visible: %+v", key, column)
		}
	}
	for _, label := range []string{
		"45.0 % (↑ 55.0 %)", "70.0 % (↑ 90.0 %)", "In game +25.0 %", "Maximum +10.0 %",
		"130 (↑ 180)", "Objective +30 ✓", catalog.UI["in_game_unavailable"],
		"900 (↓ 880)", "In game −50", "Objective −100",
	} {
		if !tester.HasExactText(label) {
			t.Errorf("missing %q in %v", label, tester.Texts())
		}
	}
	buffName := "900 · " + catalog.UI["with_all_buffs"] + " 880"
	buff, ok := tester.AccessNamed(buffName)
	if !ok || buff.Description != catalog.UI["with_all_buffs_help"] {
		t.Fatalf("buff comparison did not have an accessible explanation: %+v", buff)
	}
	snapshotLayout(t, tester, "build-stat-comparison.png")
}

func TestNativeBuffsRetainPrecisionAndLegacyEffects(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.Abilities["ultimate"] = "Ultimate"
	fraction, zero := .0375, 0.0
	value := app.OptimizationResult{
		Stats:  optimizer.StatSummary{Sources: map[string]map[string]float64{"weapon_conditional": {"AtkAdd": 25}, "set_conditional": {"AtkAdd": 0}}},
		Weapon: &decoded.Weapon{Name: "Selected Arc"},
		AllyBuffs: []app.AllyBuffSummary{
			{CharacterID: 1, CharacterName: "First ally", PropertyID: "AtkUp", Percent: true, Value: &fraction, PerStack: true, Included: true, LegacyEffectID: "ultimate"},
			{CharacterID: 2, CharacterName: "Second ally", PropertyID: "CritDamageBase", Percent: true, Value: &zero},
			{CharacterID: 3, CharacterName: "Third ally", PropertyID: "AtkAdd"},
		},
		BuffEffects: []app.TeamPreviewEffect{
			{Kind: "skill", ID: "ultimate", CharacterID: 1, SourceNames: []string{"First ally"}, Included: true},
			{Kind: "arc", ID: "arc", EquipmentName: "Matching Arc", AnyDamageTags: []string{"State.Damage.Melee"}},
		},
	}
	p := prototype{catalog: catalog}
	tester := ui.NewTester(func() { p.resultBuffs(value, message.NewPrinter(language.English)) }, 900, 650)
	for _, fragment := range []string{"+3.75% ATK · per stack", "+0% CRIT DMG", catalog.UI["ally_buff_value_unavailable"], "Selected Arc", "+25 " + catalog.Stats["AtkAdd"], catalog.UI["arc_condition_matching_damage"]} {
		if !strings.Contains(strings.Join(tester.Texts(), " | "), fragment) {
			t.Errorf("missing %q in %v", fragment, tester.Texts())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleTable, catalog.UI["ally_buffs_title"]); !ok {
		t.Error("ally buffs did not expose a comparison table")
	}
	if tester.HasExactText("First ally · Ultimate") || tester.HasExactText(catalog.UI["build_buffs_none"]) {
		t.Errorf("duplicate effect or misleading empty state: %v", tester.Texts())
	}
	tester.Close()

	onlyAlly := value
	onlyAlly.Stats = optimizer.StatSummary{}
	onlyAlly.BuffEffects = nil
	allyOnly := ui.NewTester(func() { p.resultBuffs(onlyAlly, message.NewPrinter(language.English)) }, 900, 650)
	if !allyOnly.HasExactText(catalog.UI["ally_buff_included"]) || allyOnly.HasExactText(catalog.UI["build_buffs_included"]) || allyOnly.HasExactText(catalog.UI["build_buffs_none"]) {
		t.Errorf("an applied ally bonus left a redundant empty section: %v", allyOnly.Texts())
	}
	allyOnly.Close()

	value.AllyBuffs = nil
	value.TeamAllies = []app.TeamAlly{{CharacterID: 1}}
	legacy := ui.NewTester(func() { p.resultBuffs(value, message.NewPrinter(language.English)) }, 900, 650)
	defer legacy.Close()
	if !legacy.HasExactText("First ally · Ultimate") || legacy.HasExactText(catalog.UI["ally_buffs_title"]) {
		t.Fatalf("legacy result did not retain its effect: %v", legacy.Texts())
	}
}

func TestNativeEquipmentLayoutAndCartridgeEffects(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.ForkEffects["fixture_1"] = "Arc effect in the equipment summary."
	catalog.SetEffects = map[string]string{"fixture_2": "Two-piece effect.", "fixture_4": "Four-piece effect."}
	p := prototype{service: app.NewOptimizerService(filepath.Join("..", "..", "data")), catalog: catalog, lang: "en"}
	result := app.OptimizationResult{
		Character: &decoded.Character{CharacterID: 1036, Name: "Test character"},
		Cartridge: &nte.Cartridge{SetID: "fixture", SetName: "Test cartridge"},
		Weapon:    &decoded.Weapon{ForkID: "fixture", Name: "Test Arc", Star: 1},
		Modules: []app.OptimizationModule{
			{Module: nte.Module{LocalID: "first"}}, {Module: nte.Module{LocalID: "second"}},
			{Module: nte.Module{LocalID: "third"}}, {Module: nte.Module{LocalID: "fourth"}}, {Module: nte.Module{LocalID: "fifth"}},
		},
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.resultEquipment(result, buildResultActions{}, message.NewPrinter(language.English))
	}, 1712, 960)
	defer tester.Close()
	labels := catalog.UI
	for _, label := range []string{"Two-piece effect.", "Four-piece effect."} {
		if !tester.HasExactText(label) {
			t.Fatalf("missing cartridge effect %q", label)
		}
	}
	get := func(label string) ui.Rect {
		t.Helper()
		box, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing equipment block %q", label)
		}
		return box
	}
	arc, ok := tester.AccessByRole(ui.RoleGroup, "Test Arc")
	heading := get(labels["arc_counted"])
	effectLabel, effect := get(labels["arc_effect"]), get("Arc effect in the equipment summary.")
	if !ok || heading.Y >= effectLabel.Y || effectLabel.Y >= effect.Y || effectLabel.X != effect.X ||
		effect.X < arc.Bounds.X || effect.X+effect.W > arc.Bounds.X+arc.Bounds.W ||
		effect.Y+effect.H > arc.Bounds.Y+arc.Bounds.H {
		t.Fatalf("the Arc effect was not below the header and inside its card: card=%v heading=%v label=%v effect=%v", arc.Bounds, heading, effectLabel, effect)
	}
	console, cartridge := get(labels["console_grid"]), get(labels["selected_cartridge"])
	if console.X >= arc.Bounds.X || console.Y >= cartridge.Y || cartridge.X < arc.Bounds.X {
		t.Fatalf("wide equipment should keep the grid beside the Arc and cartridge: console %+v, Arc %+v, cartridge %+v", console, arc.Bounds, cartridge)
	}
	module := func(number string) ui.Rect {
		name := strings.ReplaceAll(labels["module_label"], "{number}", number)
		card, ok := tester.AccessByRole(ui.RoleGroup, name)
		if !ok {
			t.Fatalf("missing module card %q", name)
		}
		return card.Bounds
	}
	first, second, third, fourth, fifth := module("1"), module("2"), module("3"), module("4"), module("5")
	if first.Y != second.Y || second.Y != third.Y || first.X >= second.X || second.X >= third.X || fourth.X != first.X || fourth.Y <= first.Y || fifth.Y != fourth.Y || fourth.W != first.W || fifth.W != second.W || fifth.X != second.X {
		t.Fatalf("equipment modules did not wrap after the third column: %v %v %v %v %v", first, second, third, fourth, fifth)
	}
	snapshotLayout(t, tester, "equipment-layout-wide.png")
	tester.Resize(900, 600)
	console, cartridge = get(labels["console_grid"]), get(labels["selected_cartridge"])
	if console.X != cartridge.X || console.Y >= cartridge.Y {
		t.Fatalf("compact equipment cards should stack: console %+v, cartridge %+v", console, cartridge)
	}
	snapshotLayout(t, tester, "equipment-layout-compact.png")
}

func TestNativeAdvancedResultQualityRequiresCompletedExactSearch(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		mode     string
		complete bool
		exact    bool
	}{
		{mode: "exact-objective", complete: true, exact: true},
		{mode: "exact-score", complete: true, exact: true},
		{mode: "exact-objective", complete: false},
		{mode: "fast", complete: true},
		{mode: "beta", complete: true},
		{mode: "fast-score", complete: true},
		{mode: "score", complete: true},
		{mode: "exact-unrecognized", complete: true},
		{mode: "", complete: true},
	}
	p := prototype{catalog: catalog, lang: "fr"}
	printer := message.NewPrinter(language.French)
	for _, tc := range tests {
		tester := ui.NewTester(func() {
			p.advancedDetails(app.OptimizationResult{OptimizationMode: tc.mode, Solution: optimizer.Solution{Complete: tc.complete}}, printer)
		}, 900, 600)
		confirmed := tester.HasExactText(catalog.UI["best_solution_confirmed_detail"])
		found := tester.HasExactText(catalog.UI["best_solution_found_detail"])
		tester.Close()
		if confirmed != tc.exact || found == tc.exact {
			t.Errorf("mode %q, complete %v: confirmed=%v, found=%v", tc.mode, tc.complete, confirmed, found)
		}
	}
}

func TestBuildTableFitsAvailableWidthAndKeepsManualWidths(t *testing.T) {
	columns := []ui.TableColumn{
		{ID: "rank", Width: 70, Fixed: true},
		{ID: "damage", Width: 120},
		{ID: "gain", Width: 100},
	}
	for _, tc := range []struct {
		width    float32
		wantGain float32
	}{{260, 100}, {400, 180}} {
		widths := fitBuildColumns(columns, tc.width, map[string]float32{"damage": 150})
		if len(widths) != 1 || widths["gain"] != tc.wantGain {
			t.Errorf("width %v: got %v, want only gain at %v", tc.width, widths, tc.wantGain)
		}
	}
}

func TestNativeTableKeepsMouseResizedColumnAcrossWindowWidths(t *testing.T) {
	columns := []ui.TableColumn{
		{ID: "one", Title: "Action", Width: 140},
		{ID: "two", Title: "Damage", Width: 140},
		{ID: "three", Title: "Gain", Width: 140},
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		buildTable([]int{1}, func(row int) int { return row }, columns, 130, func(_ int, _ int) {
			ui.Text("123")
		}, nil)
	}, 900, 260)
	defer tester.Close()
	header := func(name string) ui.Rect {
		t.Helper()
		for range 3 {
			tester.Frame()
		}
		value, ok := tester.AccessByRole(ui.RoleColumnHeader, name)
		if !ok {
			t.Fatalf("missing column %q", name)
		}
		return value.Bounds
	}

	last := header("Gain")
	image := tester.Image()
	// The resize divider between cells is useful, but the trailing scrollbar
	// space must blend into the final header instead of looking like a cell.
	bg := image.At(int(last.X+last.W-3), int(last.Y+last.H/2))
	for x := int(last.X+last.W) - 1; x < image.Bounds().Max.X-2; x++ {
		if got := image.At(x, int(last.Y+last.H/2)); got != bg {
			t.Fatalf("unexpected trailing header stripe at x=%d: %v, want %v", x, got, bg)
		}
	}

	before := header("Damage")
	from := ui.Point{X: before.X + before.W - 3, Y: before.Center().Y}
	tester.Drag(from, ui.Point{X: from.X + 62, Y: from.Y})
	after := header("Damage")
	if after.W < before.W+50 {
		t.Fatalf("drag did not widen the column: before %+v, after %+v", before, after)
	}
	for _, width := range []float32{650, 1140} {
		tester.Resize(width, 260)
		if got := header("Damage"); math.Abs(float64(got.W-after.W)) > 1 {
			t.Fatalf("at %.0f pixels, manual width was reset: got %.1f, want %.1f", width, got.W, after.W)
		}
	}
	snapshotLayout(t, tester, "build-table-manual-width.png")
}
