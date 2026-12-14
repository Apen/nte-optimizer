package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/target"
)

func TestNativeStrategyEditsStrictBoundsAndRestoresGoals(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	catalog.Stats = map[string]string{"CritBase": "Critical chance test", "CritDamageBase": "Critical damage test"}
	profile := app.ProfileSummary{ID: "test", MainStats: []string{"CritBase"}, Weights: map[string]float64{"CritBase": .6}}
	preset := target.BuildTarget{Goals: []target.Goal{{PropertyID: "CritBase", Minimum: .25, Percent: true}}}
	gear := app.EquipmentCatalog{Cartridges: []nte.Cartridge{{MainStats: []nte.Stat{{PropertyID: "CritDamageBase", Percent: true}}}}}
	draft := makeStrategyDraft(profile, preset, nil, gear, catalog)
	changes := 0
	exclude := ui.NewSignal(false)
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		strategyEditor(&draft, catalog, ui.NewSignal(false), exclude, func() { changes++ }, func() {})
	}, 850, 860)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	click(labels["advanced_constraints"])
	for range 30 {
		tester.Frame()
	}
	if changes != 0 || draft.settings.Goals["CritBase"].Minimum != nil {
		t.Fatalf("opening controls modified the draft: %d changes, %+v", changes, draft.settings.Goals["CritBase"])
	}
	edit := func(label, value string) {
		t.Helper()
		bounds, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing field %s", label)
		}

		tester.ClickAt(ui.Point{X: bounds.X + 12, Y: bounds.Center().Y})
		tester.Key(ui.Cmd, ui.KeyA)
		tester.Key(0, ui.KeyBackspace)
		tester.Type(value)
		tester.Key(0, ui.KeyEnter)
	}
	name, ok := tester.Find("Critical chance test")
	if !ok {
		t.Fatal("missing objective label")
	}
	tester.MoveTo(name.Center())
	tester.Advance(time.Second)
	if tip := strings.ReplaceAll(labels["reference"], "{value}", "25 %"); !tester.HasExactText(tip) {
		t.Fatalf("missing objective reference %q: %v", tip, tester.Texts())
	}
	edit(labels["min_strict"]+" Critical chance test", "18")

	edit(labels["max_strict"]+" Critical chance test", "47")
	click(labels["exclude_equipped"])
	if !tester.HasExactText(strings.ReplaceAll(labels["active_constraints_count"], "{count}", "3")) {
		t.Fatalf("constraint count did not reflect the editor: %v", tester.Texts())
	}
	settings, tunings := draft.request()
	got := tunings["CritBase"]
	if !exclude.Peek() || !got.StrictMinimum || math.Abs(got.Minimum-.18) > 1e-10 || math.Abs(got.Maximum-.47) > 1e-10 || got.Target != .25 || got.Importance != .6 {
		t.Fatalf("unexpected request: %+v / %+v", settings, got)
	}
	maximum := labels["max_strict"] + " Critical chance test"
	edit(maximum, "")
	_, tunings = draft.request()
	field, ok := tester.AccessByRole(ui.RoleTextField, maximum)
	if !ok || field.Value != "" || field.Placeholder != "—" || tunings["CritBase"].Maximum != 0 ||
		!tester.HasExactText(strings.ReplaceAll(labels["active_constraints_count"], "{count}", "2")) {
		t.Fatalf("clearing the maximum did not remove the cap: %+v, %+v", field, tunings["CritBase"])
	}
	edit(maximum, "47")
	click(strings.ReplaceAll(labels["remove_goal"], "{name}", "Critical chance test"))
	_, tunings = draft.request()
	if len(tunings) != 0 {
		t.Fatalf("removed goal still submitted: %+v", tunings)
	}
	if !tester.HasExactText(labels["no_stats"]) {
		t.Fatal("empty objectives lacked a status")
	}
	if !tester.HasExactText(strings.ReplaceAll(labels["active_constraints_count"], "{count}", "1")) {
		t.Fatal("removed objective still counted as an active constraint")
	}
	click(labels["add_objective_stat"])
	click("Critical chance test")
	_, tunings = draft.request()
	if tunings["CritBase"].Minimum != got.Minimum {
		t.Fatalf("restored goal lost limits: %+v", tunings)
	}
	edit(strings.ReplaceAll(labels["weight_for"], "{name}", "Critical chance test"), "0")
	_, tunings = draft.request()
	if tunings["CritBase"].Importance != 0 || !tester.HasExactText(labels["zero_weight_goal_hint"]) {
		t.Fatal("zero-weight objective was not identified in the editor and request")
	}
	tester.Resize(720, 660)
	tester.Frame()
	assertAligned := func(heading, field string) {
		t.Helper()
		title, titleOK := tester.Find(heading)
		input, inputOK := tester.Find(field)
		if !titleOK || !inputOK || math.Abs(float64(title.X-input.X)) > 2 || input.X+input.W > 720 {
			t.Fatalf("misaligned %q at narrow width: heading=%+v field=%+v", heading, title, input)
		}
	}
	assertAligned(labels["weight"], strings.ReplaceAll(labels["weight_for"], "{name}", "Critical chance test"))
	assertAligned(labels["objective_label"], labels["objective_label"]+" Critical chance test")
	assertAligned(labels["min_strict"], labels["min_strict"]+" Critical chance test")
	assertAligned(labels["max_strict"], labels["max_strict"]+" Critical chance test")
	snapshotLayout(t, tester, "advanced-constraints.png")
}

func TestStrategyRestoresLegacyStrictFloorAndIsolatesRequests(t *testing.T) {
	profile := app.ProfileSummary{MainStats: []string{"AtkUp"}, Weights: map[string]float64{"AtkBase": .8}}
	preset := target.BuildTarget{Goals: []target.Goal{{PropertyID: "AtkFinal", Minimum: 80}}}
	saved := app.WeightOverrides{MainStats: profile.MainStats, Weights: profile.Weights, Goals: map[string]app.SavedGoalSettings{"AtkFinal": {Target: 100, Tolerance: .1, StrictMinimum: true}}}
	draft := makeStrategyDraft(profile, preset, &saved, app.EquipmentCatalog{}, locale.PresentationCatalog{})
	settings, tunings := draft.request()
	if got := tunings["AtkFinal"]; got.Minimum != 90 || got.Importance != .8 || !got.StrictMinimum {
		t.Fatalf("legacy goal not restored: %+v", got)
	}
	settings.Weights["AtkUp"] = 0
	settings.MainStats[0] = "different"
	if draft.settings.Weights["AtkUp"] != .8 || draft.settings.MainStats[0] != "AtkUp" || saved.Weights["AtkBase"] != .8 {
		t.Fatal("request shares mutable settings")
	}
}

func TestNativeProfileSwitchFlushesEditsAndResetStaysCleared(t *testing.T) {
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
	var choices []app.ProfileSummary
	for _, profile := range profiles {
		preset, err := service.Target(profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, goal := range preset.Goals {
			if goal.PropertyID == "CritBase" && goal.Percent {
				choices = append(choices, profile)
				break
			}
		}
		if len(choices) == 2 {
			break
		}
	}
	if len(choices) != 2 {
		t.Fatal("two profiles with CRIT Rate objectives are required")
	}

	choices[1].Name = choices[0].Name
	workspace := t.TempDir()
	p := prototype{service: service, profiles: choices, catalog: catalog, lang: "en", workspace: workspace, searchOptions: newBuildSearchOptions()}
	showBuilder := ui.NewSignal(true)
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			if showBuilder.Get() {
				p.optimizerView(0, nil)
			}
		})
	}, 1180, 1200)
	defer tester.Close()
	labels := catalog.UI
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	edit := func(value string) {
		t.Helper()
		label := labels["objective_label"] + " " + catalog.Stats["CritBase"]
		bounds, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing objective input %q", label)
		}
		tester.ClickAt(ui.Point{X: bounds.X + 12, Y: bounds.Center().Y})
		tester.Key(ui.Cmd, ui.KeyA)
		tester.Type(value)
		tester.Key(0, ui.KeyEnter)
	}
	load := func() app.StrategyOverrides {
		t.Helper()
		saved, err := app.LoadStrategyOverrides(workspace)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}

	tester.Advance(400 * time.Millisecond)
	if len(load().Profiles) != 0 {
		t.Fatal("merely opening a profile wrote strategy overrides")
	}
	click(labels["search_method"])
	click(labels["search_beta"])
	click(labels["build_simulations"])
	click(labels["simulate_module_stats"])
	click(labels["build_simulations"])
	click(labels["build_stat_preferences"])
	click(labels["advanced_constraints"])
	click(labels["exclude_equipped"])
	click(labels["advanced_constraints"])
	assertSearchOptions := func() {
		t.Helper()
		if !tester.HasExactText(labels["search_beta"]) {
			t.Fatal("experimental search selection was reset")
		}
		click(labels["build_simulations"])
		if item, ok := tester.AccessByRole(ui.RoleCheckBox, labels["simulate_module_stats"]); !ok || !item.Checked {
			t.Fatal("module simulation was reset")
		}
		click(labels["build_simulations"])
		click(labels["build_stat_preferences"])
		click(labels["advanced_constraints"])
		if item, ok := tester.AccessByRole(ui.RoleCheckBox, labels["exclude_equipped"]); !ok || !item.Checked {
			t.Fatal("exclude equipped was reset")
		}
		click(labels["advanced_constraints"])
	}
	edit("61")
	click(labels["profile"])
	tester.Key(0, ui.KeyEnd)
	tester.Key(0, ui.KeyEnter)
	if got := load().Profiles[choices[0].ID].Goals["CritBase"].Target; got != .61 {
		t.Fatalf("first profile target = %v, want 0.61", got)
	}
	assertSearchOptions()
	edit("72")
	click(labels["profile"])
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	if got := load().Profiles[choices[1].ID].Goals["CritBase"].Target; got != .72 {
		t.Fatalf("second profile target = %v, want 0.72", got)
	}
	click(labels["build_stat_preferences"])
	edit("65")
	click(labels["reset"])
	assertSearchOptions()
	showBuilder.Set(false)
	tester.Frame()
	showBuilder.Set(true)
	tester.Frame()
	assertSearchOptions()
	tester.Advance(400 * time.Millisecond)
	state := load()
	if _, ok := state.Profiles[choices[0].ID]; ok {
		t.Fatal("reset profile was rewritten by a pending change or its initial controls")
	}
	if got := state.Profiles[choices[1].ID].Goals["CritBase"].Target; got != .72 {
		t.Fatalf("reset changed the other profile target to %v", got)
	}
}

func TestNativeFrenchNumberFieldAcceptsDecimalCommasAndLocalizesButtons(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	label := strings.ReplaceAll(catalog.UI["weight_for"], "{name}", "ATQ")
	var weight *ui.Signal[float64]
	tester := ui.NewTester(func() {
		weight = ui.NewSignal(.8)
		strategyNumberInput(weight, numericField{limit: 10, step: .05, label: label}, catalog, ui.NewSignal(false))
	}, 600, 300)
	defer tester.Close()
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("0,35")
	if weight.Peek() != .35 {
		t.Fatalf("comma decimal was not applied: %v", weight.Peek())
	}
	increase := strings.ReplaceAll(catalog.UI["increase_value"], "{label}", label)
	if err := tester.Click(increase); err != nil {
		t.Fatal(err)
	}
	field, ok := tester.AccessByRole(ui.RoleTextField, label)
	if weight.Peek() != .4 || !ok || field.Value != "0,40" {
		t.Fatalf("localized increase did not update the field: %v, %q", weight.Peek(), field.Value)
	}
	for _, entry := range []struct {
		input string
		want  float64
	}{{"12,50", 10}, {"-0,50", 0}, {"0,75", .75}} {
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Key(ui.Cmd, ui.KeyA)
		tester.Type(entry.input)
		if got := weight.Peek(); got != entry.want {
			t.Fatalf("weight %q = %v, want %v", entry.input, got, entry.want)
		}
	}
}

func TestNativeBuildRequiresAtLeastOneCartridgeMainStat(t *testing.T) {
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
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: t.TempDir()}
	tester := ui.NewTester(func() { p.optimizerView(0, nil) }, 1000, 900)
	defer tester.Close()
	labels := catalog.UI
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	click(labels["build_stat_preferences"])
	prefix := labels["remove_filter"] + " · "
	var current []string
	for _, element := range tester.AccessAll() {
		if element.Role == ui.RoleButton && strings.HasPrefix(element.Name, prefix) {
			current = append(current, element.Name)
		}
	}
	if len(current) == 0 {
		t.Fatal("expected the default main stats to be selected")
	}
	for _, label := range current {
		click(label)
	}
	if _, ok := tester.AccessByRole(ui.RoleAlert, labels["profile_main_stat_required"]); !ok {
		t.Fatal("empty main stats did not explain why the search is unavailable")
	}
	if button, ok := tester.AccessByRole(ui.RoleButton, labels["find_best_build"]); !ok || !button.Disabled {
		t.Fatal("search stayed available with no main stats")
	}
	tester.Advance(400 * time.Millisecond)
	state, err := app.LoadStrategyOverrides(p.workspace)
	if err != nil || len(state.Profiles) != 0 {
		t.Fatalf("invalid settings were autosaved: %+v, %v", state.Profiles, err)
	}
	click(labels["add_main_stat"])
	click(strings.TrimPrefix(current[0], prefix))
	if tester.HasExactText(labels["profile_main_stat_required"]) {
		t.Fatal("restoring a main stat did not clear the validation")
	}
	if button, ok := tester.AccessByRole(ui.RoleButton, labels["find_best_build"]); !ok || button.Disabled {
		t.Fatal("restoring a main stat did not make the search available")
	}
}

func TestNativeStrategyUsesSeparateObjectivesWithTheSameLabel(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	const label = "Shared test statistic"
	catalog.Stats = map[string]string{"CritBase": label, "CritDamageBase": label}
	draft := makeStrategyDraft(app.ProfileSummary{}, target.BuildTarget{}, nil, app.EquipmentCatalog{}, catalog)
	tester := ui.NewTester(func() {
		strategyEditor(&draft, catalog, ui.NewSignal(false), ui.NewSignal(false), func() {}, func() {})
	}, 900, 750)
	defer tester.Close()
	add := catalog.UI["add_objective_stat"]
	if err := tester.Click(add); err != nil {
		t.Fatal(err)
	}
	var candidates []ui.Rect
	for _, item := range tester.AccessAll() {
		if item.Role == ui.RoleListItem && item.Name == label {
			candidates = append(candidates, item.Bounds)
		}
	}
	if len(candidates) != 2 {
		t.Fatalf("want two objectives with the unchanged label, got %d: %v", len(candidates), tester.Texts())
	}
	tester.ClickAt(candidates[1].Center())
	if _, first := draft.settings.Goals["CritBase"]; first || !draft.settings.Goals["CritDamageBase"].Custom {
		t.Fatalf("the second label selected the wrong objective: %+v", draft.settings.Goals)
	}
	if err := tester.Click(add); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	if _, tunings := draft.request(); len(tunings) != 2 {
		t.Fatalf("the two objectives did not remain separate: %+v", tunings)
	}
}
