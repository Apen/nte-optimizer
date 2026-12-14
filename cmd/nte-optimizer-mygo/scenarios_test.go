package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
)

func TestNativeTeamSearchSelectAndRemove(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	roster := []app.WorkspaceCharacter{
		{CharacterID: 1, Name: "Lead test"},
		{CharacterID: 2, Name: "North test", TeamGear: app.WorkspaceTeamGear{ArcID: "1:2", Saved: true, SetName: "Synthetic Set", SetPieces: 4}},
		{CharacterID: 3, Name: "South test"},
		{CharacterID: 4, Name: "East test"},
	}
	arcs := []app.EquipmentCatalogArc{{ID: decoded.NetID{Slot: 1, Serial: 2}, Name: "Synthetic Arc", Star: 1}}
	var selected []app.TeamAlly
	tester := ui.NewTester(func() {
		prototype{catalog: catalog}.teamSetup(1, roster, arcs, nil, ui.NewSignal(false), func(value []app.TeamAlly) { selected = slices.Clone(value) }, func() {})
	}, 1000, 760)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	click(labels["team_setup"])
	for range 30 {
		tester.Frame()
	}
	click("Ally 1")
	if slices.ContainsFunc(availableAllies(1, 0, roster, nil), func(character app.WorkspaceCharacter) bool { return character.CharacterID == 1 }) {
		t.Fatal("active character was available as an ally")
	}
	tester.Type("NOR")
	if !tester.HasExactText("North test") || tester.HasExactText("South test") {
		t.Fatalf("incorrect picker matches: %v", tester.Texts())
	}
	click("North test")
	if !slices.Equal(selected, []app.TeamAlly{{CharacterID: 2}}) {
		t.Fatalf("incorrect ally selection: %+v", selected)
	}
	for _, label := range []string{"Synthetic Arc · ★1", "Synthetic Set · " + strings.ReplaceAll(labels["team_set_pieces"], "{count}", "4"), labels["team_saved_gear"]} {
		if !tester.HasExactText(label) {
			t.Fatalf("missing saved gear label %q", label)
		}
	}
	click("Ally 2")
	if slices.ContainsFunc(availableAllies(1, 1, roster, selected), func(character app.WorkspaceCharacter) bool { return character.CharacterID == 2 }) {
		t.Fatal("first ally was available for a second slot")
	}
	click("South test")
	click("Ally 3")
	click("East test")
	if _, ok := tester.Find("Ally 4"); ok {
		t.Fatal("unexpected fourth ally slot")
	}
	if !tester.HasExactText("3/3") {
		t.Fatal("the team summary did not show all three allies")
	}
	click("Ally 1")
	if item, ok := tester.AccessByRole(ui.RoleButton, "North test"); !ok || !item.Checked {
		t.Fatalf("the current ally was not selected in the picker: %+v", item)
	}
	click(labels["team_no_ally"])
	if !slices.Equal(selected, []app.TeamAlly{{CharacterID: 3}, {CharacterID: 4}}) || tester.HasExactText("Synthetic Arc · ★1") {
		t.Fatalf("removing the first ally did not update the team: %+v", selected)
	}
	if !tester.HasExactText("2/3") {
		t.Fatal("the team summary did not update after removing an ally")
	}
	click("Ally 3")
	tester.Type("NOR")
	click("North test")
	if !slices.Equal(selected, []app.TeamAlly{{CharacterID: 3}, {CharacterID: 4}, {CharacterID: 2}}) {
		t.Fatalf("the removed ally could not be added again: %+v", selected)
	}
}

func TestNativeProgressionAndArcStackControls(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	var progression *app.Progression
	valid := true
	var stacks int
	var key app.ArcConditionKey
	condition := app.ArcConditionOption{ArcConditionKey: app.ArcConditionKey{CharacterID: 2, ForkID: "test-arc", Trigger: "test"}, ArcName: "Test Arc", MaxStacks: 3}
	tester := ui.NewTester(func() {
		busy := ui.NewSignal(false)
		progressionInputs("Test character", app.Progression{Level: 35, Breakthrough: 2}, nil, labels, busy, func(value *app.Progression, ok bool) { progression, valid = value, ok })
		arcConditionInputs([]app.ArcConditionOption{condition}, nil, nil, labels, busy, func(value app.ArcConditionKey, count int) { key = value; stacks = count })
	}, 900, 760)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	checkbox := "Test character · " + labels["simulate_progression"]
	click(checkbox)
	if progression == nil || *progression != (app.Progression{Level: 35, Breakthrough: 2}) {
		t.Fatalf("bad initial simulation: %+v", progression)
	}
	click("Test character · " + labels["level"])
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)
	if valid || progression != nil {
		t.Fatalf("empty level accepted: %+v", progression)
	}
	if field, ok := tester.AccessByRole(ui.RoleTextField, "Test character · "+labels["level"]); !ok || !field.Invalid {
		t.Fatal("empty level was not exposed as invalid")
	}
	tester.Type("40.5")
	if valid || progression != nil {
		t.Fatalf("fractional level accepted: %+v", progression)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("9007199254740992")
	if valid || progression != nil {
		t.Fatal("level outside the common exact integer range was accepted")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("40")
	if !valid || progression == nil || progression.Level != 40 {
		t.Fatalf("valid level rejected: %+v", progression)
	}
	click("Test Arc")
	click("Stacks: 3")
	if key != condition.ArcConditionKey || stacks != 3 {
		t.Fatalf("wrong Arc effect: %+v (%d)", key, stacks)
	}
	click(checkbox)
	if progression != nil {
		t.Fatalf("progression still overridden: %+v", progression)
	}
}

func TestNativeArcPreviewUsesTheCopyAvailableAtCharacterPriority(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, "workspace")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{
		Characters: []decoded.Character{{CharacterID: 1036, Level: 40, BreakthroughLevel: 2}, {CharacterID: 1004}},
		Weapons: []decoded.Weapon{
			{ID: decoded.NetID{Slot: 4, Serial: 1}, ForkID: "fork_DemonBlade", Level: 50, Breakthrough: 1, Star: 1},
			{ID: decoded.NetID{Slot: 4, Serial: 2}, ForkID: "fork_DemonBlade", Level: 80, Breakthrough: 6, Star: 5, EquippedCharacterID: 1004},
		},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := os.ReadFile("../../internal/testdata/optimizer/native_demo_inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, payload := range map[string][]byte{"decoded_state.json": data, "inventory.json": inventory} {
		if err := os.WriteFile(filepath.Join(dir, name), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := prototype{service: app.NewOptimizerService(filepath.Join("..", "..", "data")), workspace: workspace}
	for _, tc := range []struct {
		priority []int
		level    int
	}{
		{[]int{1004, 1036}, 50},
		{[]int{1036, 1004}, 80},
	} {
		if _, err := app.SaveCharacterPriority(workspace, tc.priority); err != nil {
			t.Fatal(err)
		}
		service, err := p.optimizerWithReservations(1036)
		if err != nil {
			t.Fatal(err)
		}
		preview, err := service.PreviewTeam(workspace, "zankou", "en", "fork_DemonBlade", nil)
		if err != nil {
			t.Fatal(err)
		}
		if preview.ActiveArcProgression == nil || preview.ActiveArcProgression.Level != tc.level {
			t.Fatalf("priority %v: preview Arc progression = %+v, want level %d", tc.priority, preview.ActiveArcProgression, tc.level)
		}
	}
	if _, err := app.SaveCharacterPriority(workspace, []int{1004, 1036}); err != nil {
		t.Fatal(err)
	}
	profiles, err := p.service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range profiles {
		if profile.ID == "zankou" {
			p.profiles = []app.ProfileSummary{profile}
			break
		}
	}
	p.catalog, err = locale.LoadPresentation(p.service.DataDir, "en")
	if err != nil {
		t.Fatal(err)
	}
	p.lang = "en"
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	p.ctx, p.workers = ctx, &workers
	defer func() { cancel(); workers.Wait() }()
	tester := ui.NewTester(func() { p.optimizerView(1036, nil) }, 1180, 2100)
	defer tester.Close()
	labels := p.catalog.UI
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	if !tester.HasExactText(labels["select_arc"]) {
		t.Fatal("missing initial Arc placeholder")
	}
	click(labels["arc"])
	if _, ok := tester.AccessByRole(ui.RoleListItem, labels["select_arc"]); ok {
		t.Fatal("the Arc placeholder was selectable")
	}
	equipment, err := app.LoadEquipmentCatalog(p.workspace, p.service.DataDir, p.lang)
	if err != nil {
		t.Fatal(err)
	}
	options := buildArcOptions(1036, nil, equipment.Arcs, nil, p.catalog)
	click(options[0].label)
	click(labels["build_simulations"])
	waitFor := labels["arc_progression"] + " · " + labels["simulate_progression"]
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if _, ok := tester.Find(waitFor); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	click(waitFor)
	if !tester.HasExactText("Ravenous Blade · Level 50") || tester.HasExactText("Ravenous Blade · Level 80") {
		t.Fatalf("selector did not use the resolved Arc level: %v", tester.Texts())
	}
	tester.Advance(400 * time.Millisecond)
	saved, err := app.LoadStrategyOverrides(p.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Profiles["zankou"].ArcForkID; got != options[0].id {
		t.Fatalf("resolved label changed the saved Arc: got %q, want %q", got, options[0].id)
	}
	snapshotLayout(t, tester, "arc-progression.png")
	arcLevel := labels["arc_progression"] + " · " + labels["level"]
	click(arcLevel)
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)
	tester.Type("20")
	tier := labels["arc_progression"] + " · " + labels["progression_ascension"]
	click(tier)
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("0")
	click(labels["character_progression"] + " · " + labels["simulate_progression"])
	calculateAndSave := func() *app.OptimizationResult {
		t.Helper()
		click(labels["find_best_build"])
		waitUntil := time.Now().Add(5 * time.Second)
		save := strings.ReplaceAll(labels["save_local_build"], "{number}", "1")
		for time.Now().Before(waitUntil) {
			tester.Frame()
			if _, ok := tester.Find(save); ok {
				click(save)
				result, err := app.SavedOptimizationResult(workspace, 1036)
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("build did not reach a savable result: %v", tester.Texts())
		return nil
	}
	simulated := calculateAndSave()
	if simulated.Progression == nil || simulated.Progression.Character == nil || simulated.Progression.Arc == nil || *simulated.Progression.Arc != (app.Progression{Level: 20, Breakthrough: 0}) {
		t.Fatalf("calculation did not apply both simulations: %+v", simulated.Progression)
	}
	const trigger = "wearer_deals_incantation_damage"
	hasEffect := func(result *app.OptimizationResult) bool {
		return slices.ContainsFunc(result.BuffEffects, func(effect app.TeamPreviewEffect) bool {
			return effect.ID == "ravenous_blade_wearer_incantation_crit_damage" && effect.Trigger == trigger
		})
	}
	if hasEffect(simulated) {
		t.Fatal("an unconfirmed Arc condition appeared in the build")
	}
	click(labels["configuration"])
	condition := "Zankou · Ravenous Blade · " + labels["team_trigger_"+trigger]
	if _, ok := tester.Find(condition); ok {
		t.Fatal("Arc condition was visible while the team panel was collapsed")
	}
	click(labels["team_setup"])
	click(condition)
	fourStacks := strings.ReplaceAll(labels["arc_condition_stacks"], "{count}", "4")
	click(fourStacks)
	click(labels["team_setup"])
	if _, ok := tester.Find(condition); ok {
		t.Fatal("closing the team panel did not hide the Arc condition")
	}
	click(labels["team_setup"])
	if !tester.HasExactText(fourStacks) {
		t.Fatal("reopening the team panel lost the confirmed stacks")
	}
	snapshotLayout(t, tester, "arc-condition-confirmed.png")
	confirmed := calculateAndSave()
	if !hasEffect(confirmed) || confirmed.Stats.DerivedConditional["CritDamageBase"] <= confirmed.Stats.Derived["CritDamageBase"] {
		t.Fatal("the confirmed Arc effect did not affect the buffed build")
	}
	click(labels["configuration"])
	click(labels["arc"])
	click(labels["no_arc"])
	if _, ok := tester.Find(arcLevel); ok {
		t.Fatal("Arc progression was still editable after selecting no Arc")
	}
	cleared := calculateAndSave()
	if cleared.Progression == nil || cleared.Progression.Character == nil || cleared.Progression.Arc != nil || cleared.Weapon != nil || hasEffect(cleared) {
		t.Fatalf("deselecting the Arc changed the wrong simulation: %+v", cleared.Progression)
	}
	request, err := app.PrepareSavedOptimization(p.service, workspace, "", simulated.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	request.Weights.SimulateCartridgeMainStats = true
	request.Weights.Progression = cleared.Progression
	baseline, err := app.OptimizeSavedProject(ctx, p.service, workspace, p.lang, "fast", request)
	if err != nil {
		t.Fatal(err)
	}
	if buildSignature(*cleared) != buildSignature(baseline) || !reflect.DeepEqual(cleared.Solution.Placements, baseline.Solution.Placements) || buildScore(*cleared) != buildScore(baseline) {
		t.Fatal("native build differs from a direct calculation with the same options")
	}
}

func TestBuildArcOptionsUsesBestCopyOutsideTheTeam(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	compatible := []app.ArcCompatibleCharacter{{CharacterID: 1}}
	roster := []app.WorkspaceCharacter{{CharacterID: 2, TeamGear: app.WorkspaceTeamGear{ArcID: "1:2"}}}
	arcs := []app.EquipmentCatalogArc{
		{Weapon: decoded.Weapon{ID: decoded.NetID{Slot: 1, Serial: 1}, ForkID: "test", Name: "Test Arc", Level: 50}, CompatibleCharacters: compatible},
		{Weapon: decoded.Weapon{ID: decoded.NetID{Slot: 1, Serial: 2}, ForkID: "test", Name: "Test Arc", Level: 80}, CompatibleCharacters: compatible},
		{Weapon: decoded.Weapon{ID: decoded.NetID{Slot: 1, Serial: 3}, ForkID: "other", Name: "Other Arc", Level: 60}, CompatibleCharacters: compatible},
	}
	if got := buildArcOptions(1, roster, arcs, nil, catalog); !slices.Equal(got, []selectOption{{"test", "Test Arc · Level 80"}, {"other", "Other Arc · Level 60"}, {app.NoArcForkSelection, catalog.UI["no_arc"]}}) {
		t.Fatalf("unexpected Arc choices: %v", got)
	}
	if got := buildArcOptions(1, roster, arcs, []app.TeamAlly{{CharacterID: 2}}, catalog); !slices.Equal(got, []selectOption{{"other", "Other Arc · Level 60"}, {"test", "Test Arc · Level 50"}, {app.NoArcForkSelection, catalog.UI["no_arc"]}}) {
		t.Fatalf("ally did not reserve the exact Arc copy: %v", got)
	}
}

func TestNativeTeamSelectionSurvivesNavigationAndRelaunch(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	service := app.NewOptimizerService(data)
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	snapshot := []byte(`{"schema_version":1,"inventory":{},"state":{"characters":[{"characterId":1036,"name":"Zankou","level":70,"breakthroughLevel":5},{"characterId":1004,"name":"Lacrimosa","level":65,"breakthroughLevel":4}]}}`)
	if err := os.WriteFile(filepath.Join(workspace, "account_snapshot.json"), snapshot, 0600); err != nil {
		t.Fatal(err)
	}

	defaults, err := app.PrepareSavedOptimization(service, root, "", "zankou")
	if err != nil {
		t.Fatal(err)
	}
	defaults.Weights.TeamAllies = []app.TeamAlly{{CharacterID: 9999}}
	if _, err := app.SaveProfileSettings(root, "zankou", defaults.Weights); err != nil {
		t.Fatal(err)
	}
	run := func(relaunch bool) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		var workers sync.WaitGroup
		defer func() { cancel(); workers.Wait() }()
		p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: root, ctx: ctx, workers: &workers}
		tester := ui.NewTester(func() {
			p.desktopLanguage(ui.NewSignal("characters"), ui.NewSignal(0), ui.NewSignal(0), newImportModel(app.AccountImportSummary{}), func(string) {})
		}, 1180, 1300)
		defer tester.Close()
		labels := catalog.UI
		click := func(label string) {
			t.Helper()
			if err := tester.Click(label); err != nil {
				t.Fatalf("%v", err)
			}
		}
		openTeam := func() {
			click(labels["create_build"] + " · Zankou")
			click(labels["team_setup"])
			for range 30 {
				tester.Frame()
			}
		}
		assertAlly := func() {
			t.Helper()
			if !tester.HasExactText("Lacrimosa") || !tester.HasExactText(labels["team_scanned_gear"]) {
				t.Fatal("Lacrimosa was not restored in the team")
			}
		}
		openTeam()
		if !relaunch {
			click("Ally 1")
			snapshotLayout(t, tester, "team-picker.png")
			click("Lacrimosa")
			snapshotLayout(t, tester, "team-selection.png")
			assertAlly()
			click(labels["nav_characters"])
			openTeam()
		}
		assertAlly()
	}
	run(false)
	run(true)
	settings, err := app.LoadStrategyOverrides(root)
	if err != nil {
		t.Fatal(err)
	}
	if allies := settings.Profiles["zankou"].TeamAllies; !slices.Equal(allies, []app.TeamAlly{{CharacterID: 1004}}) {
		t.Fatalf("unexpected saved allies after the roster changed: %+v", allies)
	}
}
