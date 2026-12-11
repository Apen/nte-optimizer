package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
)

func TestCharacterStateUsesObservedPanelAndShowsEquippedGear(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	catalog.Abilities["test-passive"] = "Test active passive"
	catalog.ForkEffects["demo_2"] = "For <lv>{0}</>, then {1}."
	catalog.ForkEffectParameters["demo_2"] = []decoded.ForkEffectParameter{{Value: .125, IsPercent: true}}
	catalog.SetEffects["TestSet_2"] = "Observed localized effect"
	catalog.SetEffects["CartridgeSet_2"] = "Equipped cartridge two-piece effect"
	catalog.SetEffects["CartridgeSet_4"] = "Equipped cartridge four-piece effect"
	attack, crit, bond := 1748.25, .73, 10
	snapshot := app.CharacterGameState{
		Character: decoded.Character{
			CharacterID: 1036, Name: "Test character", Level: 70, BreakthroughLevel: 5, BondLevel: &bond,
			RecordedAwakeningLevels: []int{1, 4},
			PassiveReferences:       []string{"test-passive"},
			Skills:                  []decoded.CharacterSkill{{Category: "Ability.Skill", Level: 8}},
			ObservedAtLogin:         decoded.ObservedLoginState{ActiveEquipmentBuffs: []decoded.ActiveEquipmentBuff{{SetID: "TestSet", SetName: "Test set", Pieces: 2, Effect: "raw effect"}}},
		},
		ObservedPanelStats: &decoded.CharacterStats{MaxHP: 23471.475, Attack: &attack, CritRate: &crit},
		Stats:              &optimizer.StatSummary{Derived: map[string]float64{"AtkFinal": 1744, "AtkBase": 1230}, DerivedConditional: map[string]float64{"AtkFinal": 2217}},
		Weapon:             &app.EquipmentCatalogArc{Weapon: decoded.Weapon{ForkID: "demo", Name: "Test Arc", Star: 2}},
		Cartridges:         []nte.Cartridge{{LocalID: "c1", SetID: "CartridgeSet", SetName: "Test cartridge"}},
		Modules:            []nte.Module{{LocalID: "m1", Geometry: "H_2", EquippedPlacement: &nte.Placement{Row: 2, Column: 3}, SubStats: []nte.Stat{{PropertyID: "CritBase", Value: .025, Percent: true}}}},
	}
	p := prototype{catalog: catalog, lang: "en"}
	tester := ui.NewTester(func() { p.characterSnapshot(snapshot) }, 1100, 1500)
	defer tester.Close()
	for _, label := range []string{"Test character", "✓ Test active passive", "1,748", "23,471", "73.0 %", "Test Arc", "Test cartridge", labels["equipped_modules"], strings.ToUpper(labels["secondary_attributes_inactive"]), "For 12.5 %, then ….", "Observed localized effect", "Equipped cartridge two-piece effect", "Equipped cartridge four-piece effect", labels["effect_values_unresolved"]} {
		if !tester.HasExactText(label) {
			t.Errorf("missing %q in %v", label, tester.Texts())
		}
	}
	if heading, ok := tester.AccessByRole(ui.RoleHeading, "Test character"); !ok || heading.Level != 1 {
		t.Fatalf("the character did not expose a page heading: %+v", heading)
	}
	for _, label := range []string{"1,744", "1,230", "2,217", "raw effect", labels["no_arc_equipped"]} {
		if tester.HasExactText(label) {
			t.Errorf("unexpected %q", label)
		}
	}
}

func TestCurrentStatsUsesOnlyFinalCalculatedValues(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	values := optimizer.StatSummary{Derived: map[string]float64{
		"AtkBase": 1230, "AtkUp": .038, "AtkAdd": 468, "AtkFinal": 1744, "DefFinal": 996, "HPFinal": 23471, "CritBase": .83, "DefenseIgnoreBase": .15,
	}, DerivedConditional: map[string]float64{"AtkFinal": 2217}}
	tester := ui.NewTester(func() { currentGameStats(nil, &values, catalog, "en") }, 900, 600)
	defer tester.Close()
	for _, text := range []string{catalog.UI["current_stats_description"], "1,744", "996", "23,471", "83.0 %"} {
		if !tester.HasExactText(text) {
			t.Errorf("missing %q", text)
		}
	}
	for _, text := range []string{"1,230", "468", "2,217", "15.0 %"} {
		if tester.HasExactText(text) {
			t.Errorf("unexpected %q", text)
		}
	}
	empty := ui.NewTester(func() { currentGameStats(nil, nil, catalog, "en") }, 900, 600)
	defer empty.Close()
	if !empty.HasExactText(catalog.UI["no_stats_available"]) {
		t.Fatal("missing empty-state message")
	}
}

func TestCharacterStateErrorAndEffectFormatting(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), lang)
		if err != nil {
			t.Fatal(err)
		}
		failure := apperrors.New("calibration_conflict", errors.New("private account detail"))
		if text := applicationErrorLabel(catalog.UI, failure); text != catalog.UI["error_calibration_conflict"] {
			t.Errorf("%s error label = %q", lang, text)
		}
	}
	value, unresolved := formatGameEffect("{0} and {1}", []decoded.ForkEffectParameter{{Value: 1.234567}}, message.NewPrinter(language.English))
	if value != "1.235 and …" || !unresolved {
		t.Fatalf("effect %q, unresolved %v", value, unresolved)
	}
}

func TestNativeObservedPanelUsesThreeColumnsAndLeavesUnobservedStatsOut(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	for id, label := range map[string]string{"AtkFinal": "A test attack", "CritBase": "B test critical rate", "HPFinal": "C test health", "Endurance": "D test endurance", "DefFinal": "E unobserved defense"} {
		catalog.Stats[id] = label
	}
	attack, crit, endurance := 123., .12, 88.
	observed := decoded.CharacterStats{MaxHP: 1500, Attack: &attack, CritRate: &crit, Endurance: &endurance}
	calculated := optimizer.StatSummary{Derived: map[string]float64{"DefFinal": 981}}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		currentGameStats(&observed, &calculated, catalog, "en")
	}, 1350, 620)
	defer tester.Close()
	heading := catalog.UI["current_stats"]
	if value, ok := tester.AccessByRole(ui.RoleHeading, heading); !ok || value.Level != 2 {
		t.Fatalf("the stats panel lacks a heading: %+v", value)
	}
	cell := func(id string) ui.Rect {
		t.Helper()
		value, ok := tester.Find(catalog.Stats[id])
		if !ok {
			t.Fatalf("missing observed value %q", id)
		}
		return value
	}
	a, b, c, d := cell("AtkFinal"), cell("CritBase"), cell("HPFinal"), cell("Endurance")
	if a.Y != b.Y || b.Y != c.Y || d.Y <= c.Y {
		t.Fatalf("wide layout did not use three columns: %v %v %v %v", a, b, c, d)
	}
	tester.Resize(670, 620)
	tester.Frame()
	a, b, c, d = cell("AtkFinal"), cell("CritBase"), cell("HPFinal"), cell("Endurance")
	if a.Y != b.Y || c.Y <= b.Y || d.Y != c.Y {
		t.Fatalf("compact layout did not use two columns: %v %v %v %v", a, b, c, d)
	}
	if tester.HasExactText(catalog.Stats["DefFinal"]) || tester.HasExactText("981") {
		t.Fatal("an unobserved calculated stat entered the observed panel")
	}
	snapshotLayout(t, tester, "character-observed-stats-compact.png")
}

func TestNativeEquippedModulesKeepTheirColumnWidthOnTheLastRow(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := app.CharacterGameState{Character: decoded.Character{CharacterID: 1036, Name: "Test character"}}
	for range 5 {
		snapshot.Modules = append(snapshot.Modules, nte.Module{Geometry: "H_2"})
	}
	p := prototype{catalog: catalog, lang: "en"}
	tester := ui.NewTester(func() { p.characterSnapshot(snapshot) }, 1712, 1350)
	defer tester.Close()
	module := func(number string) ui.Rect {
		t.Helper()
		label := strings.ReplaceAll(catalog.UI["module_label"], "{number}", number) + " · " + catalog.Geometries["H_2"]
		card, ok := tester.AccessByRole(ui.RoleGroup, label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return card.Bounds
	}
	first, second, third, fourth, fifth := module("1"), module("2"), module("3"), module("4"), module("5")
	if first.Y != second.Y || first.Y != third.Y || first.X >= second.X || second.X >= third.X || fourth.X != first.X || fourth.Y <= first.Y || fifth.Y != fourth.Y {
		t.Fatalf("equipped modules did not wrap in rows of three: %v %v %v %v %v", first, second, third, fourth, fifth)
	}
	if fourth.X != first.X || fourth.W != first.W || fifth.X != second.X || fifth.W != second.W {
		t.Fatalf("partial row changed card widths: %v %v %v %v", first, second, fourth, fifth)
	}
	tester.Resize(900, 1350)
	first, second, third, fifth = module("1"), module("2"), module("3"), module("5")
	if first.Y != second.Y || third.Y <= first.Y || fifth.X != first.X || fifth.W != first.W {
		t.Fatalf("compact module grid did not retain equal widths: %v %v %v %v", first, second, third, fifth)
	}
}
