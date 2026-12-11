package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
)

func TestSuggestedRotationFromGameDataConsumesBurstAndWarnsForMissingReaction(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	template, types, ok, err := readRotationInputs(data, 1036)
	if err != nil || !ok {
		t.Fatalf("rotation inputs: %v (%v)", err, ok)
	}
	result := app.OptimizationResult{
		Character:  &decoded.Character{CharacterID: 1036},
		TeamAllies: []app.TeamAlly{{CharacterID: 1075}, {CharacterID: 1054}, {CharacterID: 1042}},
		BuffEffects: []app.TeamPreviewEffect{
			{ID: "blackbird", CharacterID: 1042, Trigger: "ultimate", Included: true},
			{ID: "iroi", CharacterID: 1075, Trigger: "redirect_press", Included: true},
		},
	}
	steps, missing, err := suggestRotation(result, template, types)
	if err != nil || missing != "" {
		t.Fatalf("unexpected rotation status %q: %v", missing, err)
	}
	var ids []string
	for _, step := range steps {
		if step.Buff != nil {
			ids = append(ids, step.Buff.effects[0].ID)
		} else {
			ids = append(ids, step.ID)
		}
	}
	if !slices.Equal(ids, []string{"open", "scorch", "nova", "discord", "break", "iroi", "burst"}) {
		t.Fatalf("rotation order: %v", ids)
	}
	result.TeamAllies = nil
	steps, missing, err = suggestRotation(result, template, types)
	if err != nil || missing != "rotation_reaction_discord" || slices.ContainsFunc(steps, func(step rotationStep) bool { return step.ID == "discord" }) {
		t.Fatalf("unavailable reaction state %q %v: %v", missing, steps, err)
	}
}

func TestNativeBurstReusesSharedTriggersAndSchedulesShortBuffsLast(t *testing.T) {
	effects := []app.TeamPreviewEffect{
		{ID: "set", CharacterID: 2, Trigger: "ultimate", SourceIDs: []int{2, 1}, Duration: 20, Included: true},
		{ID: "short", CharacterID: 3, Trigger: "ultimate", Duration: 15, Included: true},
		{ID: "long", CharacterID: 1, Trigger: "ultimate", Duration: 20, Included: true},
		{ID: "heal", CharacterID: 2, Trigger: "healing", RotationAction: "redirect_press", Duration: 20, Included: true},
		{ID: "not-modeled", CharacterID: 2, Trigger: "ultimate"},
	}
	steps := planBurst(effects)
	expected := []struct {
		character int
		action    string
		effects   []string
	}{
		{1, "ultimate", []string{"long", "set"}},
		{2, "redirect_press", []string{"heal"}},
		{3, "ultimate", []string{"short"}},
	}
	if len(steps) != len(expected) {
		t.Fatalf("got %d burst steps, want %d", len(steps), len(expected))
	}
	for i, step := range steps {
		var ids []string
		for _, effect := range step.effects {
			ids = append(ids, effect.ID)
		}
		want := expected[i]
		if step.character != want.character || step.action != want.action || !slices.Equal(ids, want.effects) {
			t.Errorf("step %d: character %d, action %q, effects %v; want %+v", i+1, step.character, step.action, ids, want)
		}
	}
}

func TestNativeRotationShowsWarningAndPlayableStepsInOrder(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{service: app.NewOptimizerService(data), catalog: catalog, lang: "fr"}
	result := app.OptimizationResult{Character: &decoded.Character{CharacterID: 1036, Name: "Zankou"}}
	tester := ui.NewTester(func() { p.resultRotation(result, nil) }, 920, 660)
	defer tester.Close()
	labels := catalog.UI
	warning := strings.ReplaceAll(labels["rotation_missing_reaction"], "{reaction}", labels["rotation_reaction_discord"])
	if _, ok := tester.AccessByRole(ui.RoleStatus, warning); !ok {
		t.Fatalf("missing reaction warning: %v", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleList, labels["rotation_suggested_title"]); !ok {
		t.Fatal("rotation steps were not exposed as a list")
	}
	shown := tester.Texts()
	open := slices.Index(shown, labels["rotation_open_cycle"])
	burst := slices.Index(shown, labels["rotation_zankou_burst"])
	if open < 0 || burst <= open || tester.HasExactText(labels["rotation_trigger_discord"]) {
		t.Fatalf("remaining steps did not reflect the available lineup: %v", tester.Texts())
	}
	snapshotLayout(t, tester, "rotation-missing-reaction.png")
}

func TestNativeBurstRotationShowsTriggerDurationAndFinisher(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{catalog: catalog, lang: "fr"}
	result := app.OptimizationResult{
		Character: &decoded.Character{CharacterID: 1, Name: "Lead test"},
		BuffEffects: []app.TeamPreviewEffect{
			{ID: "heal", EquipmentName: "Healing Arc", CharacterID: 2, Trigger: "healing", RotationAction: "redirect_press", Duration: 20, Included: true},
			{ID: "unused", EquipmentName: "Unused Arc", CharacterID: 3, Trigger: "ultimate"},
		},
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.resultRotation(result, []app.WorkspaceCharacter{{CharacterID: 2, Name: "Support test"}})
	}, 900, 600)
	defer tester.Close()
	labels := catalog.UI
	steps := tester.Texts()
	start := slices.Index(steps, "Support test · "+labels["rotation_action_redirect_press"])
	effect := slices.Index(steps, "Healing Arc · "+strings.ReplaceAll(labels["buff_duration_seconds"], "{seconds}", "20")+" · "+labels["team_trigger_healing"])
	finish := slices.Index(steps, "Lead test · "+labels["rotation_action_ultimate"])
	if start < 0 || effect <= start || finish <= effect || !tester.HasExactText(labels["rotation_burst_finish"]) || tester.HasExactText("Unused Arc") {
		t.Fatalf("setup, effect, and finisher were not displayed in order: %v", steps)
	}
	snapshotLayout(t, tester, "rotation-burst.png")
}
