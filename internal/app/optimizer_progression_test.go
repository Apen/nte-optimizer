package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/nte"
)

const progressionTestForkID = "fork_DemonBlade"

func writeProgressionTestAccount(t *testing.T, stage int) (string, decoded.NetID) {
	t.Helper()
	const characterID = 1036
	equippedID := decoded.NetID{Slot: 1, Serial: 1}
	selectedID := decoded.NetID{Slot: 1, Serial: 2}
	inventory := nte.Inventory{
		Modules: []nte.Module{{
			LocalID: "equipped-module", Geometry: "H_2", Area: 2, Level: 20, EquippedCharacterID: characterID,
		}},
		Cartridges: []nte.Cartridge{{
			LocalID: "equipped-cartridge", GameItemID: "Incantation_orange", SetID: "Suit4", Level: 20, EquippedCharacterID: characterID,
			MainStats: []nte.Stat{{PropertyID: "CritDamageBase", Value: .6, Percent: true}},
		}},
	}
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{
		Characters: []decoded.Character{{
			CharacterID: characterID, Level: 40, BreakthroughLevel: stage, ForkNetID: &equippedID,
			Skills: []decoded.CharacterSkill{{AbilityID: "GA_Zankou_Melee", Level: 1}},
		}},
		Weapons: []decoded.Weapon{
			{ID: equippedID, ForkID: progressionTestForkID, Level: 40, Breakthrough: stage, Star: 1},
			{ID: selectedID, ForkID: progressionTestForkID, Level: 50, Breakthrough: 3, Star: 1},
		},
	}
	if err := writeAccountData(dir, inventory, state); err != nil {
		t.Fatal(err)
	}
	return dir, selectedID
}

func TestPublicOptimizerUsesScannedCharacterAndArcProgression(t *testing.T) {
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	for _, tc := range []struct {
		name        string
		stage       int
		wantBaseATK float64
		wantArcATK  float64
	}{
		{"before breakthrough", 2, 328, 275},
		{"after breakthrough", 3, 370, 301},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, selectedID := writeProgressionTestAccount(t, tc.stage)
			result, err := service.OptimizeFlexibleProjectWithArc(context.Background(), dir, "zankou", true, "en", "score", nil, progressionTestForkID)
			if err != nil {
				t.Fatal(err)
			}
			if result.Character == nil || result.Character.Level != 40 || result.Character.BreakthroughLevel != tc.stage {
				t.Fatalf("unexpected character: %+v", result.Character)
			}
			if result.Weapon == nil || result.Weapon.ID != selectedID || result.Weapon.Level != 50 || result.Weapon.Breakthrough != 3 {
				t.Fatalf("unexpected selected Arc: %+v", result.Weapon)
			}
			if result.CurrentStats == nil {
				t.Fatal("expected a scanned equipment comparison")
			}
			if buildATK, currentATK := result.Stats.Sources["base"]["AtkBase"], result.CurrentStats.Sources["base"]["AtkBase"]; buildATK != tc.wantBaseATK || currentATK != tc.wantBaseATK {
				t.Fatalf("character base ATK: build = %v, current = %v, want %v", buildATK, currentATK, tc.wantBaseATK)
			}
			if buildATK, currentATK := result.Stats.Sources["weapon"]["AtkBase"], result.CurrentStats.Sources["weapon"]["AtkBase"]; buildATK != 349 || currentATK != tc.wantArcATK {
				t.Fatalf("Arc base ATK: build = %v, current = %v, want 349 and %v", buildATK, currentATK, tc.wantArcATK)
			}
		})
	}
}

func TestPublicOptimizerSimulatesProgressionOnlyForTheBuild(t *testing.T) {
	dir, selectedID := writeProgressionTestAccount(t, 2)
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	weights := map[string]float64{"CritBase": 1}
	service.WeightOverrides = &WeightOverrides{Weights: weights}
	run := func() OptimizationResult {
		t.Helper()
		result, err := service.OptimizeFlexibleProjectWithArc(context.Background(), dir, "zankou", true, "en", "score", nil, progressionTestForkID)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	baseline := run()
	if baseline.Damage == nil || len(baseline.Damage.Current) == 0 {
		t.Fatal("fixture must produce current damage estimates")
	}
	for _, tc := range []struct {
		name          string
		override      ProgressionSimulation
		characterATK  float64
		arcATK        float64
		characterTier Progression
		arcTier       Progression
	}{
		{"character only", ProgressionSimulation{Character: &Progression{Level: 40, Breakthrough: 3}}, 370, 349, Progression{40, 3}, Progression{50, 3}},
		{"Arc only", ProgressionSimulation{Arc: &Progression{Level: 20, Breakthrough: 0}}, 328, 128, Progression{40, 2}, Progression{20, 0}},
		{"character and Arc", ProgressionSimulation{Character: &Progression{Level: 60, Breakthrough: 4}, Arc: &Progression{Level: 60, Breakthrough: 4}}, 494, 422, Progression{60, 4}, Progression{60, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service.WeightOverrides = &WeightOverrides{Progression: &tc.override, Weights: weights}
			result := run()
			if result.Character == nil || result.Character.Level != tc.characterTier.Level || result.Character.BreakthroughLevel != tc.characterTier.Breakthrough {
				t.Fatalf("unexpected build character: %+v", result.Character)
			}
			if result.Weapon == nil || result.Weapon.ID != selectedID || result.Weapon.Star != 1 ||
				result.Weapon.Level != tc.arcTier.Level || result.Weapon.Breakthrough != tc.arcTier.Breakthrough {
				t.Fatalf("unexpected build Arc: %+v", result.Weapon)
			}
			if got := result.Stats.Sources["base"]["AtkBase"]; got != tc.characterATK {
				t.Fatalf("character ATK = %v, want %v", got, tc.characterATK)
			}
			if got := result.Stats.Sources["weapon"]["AtkBase"]; got != tc.arcATK {
				t.Fatalf("Arc ATK = %v, want %v", got, tc.arcATK)
			}
			if !reflect.DeepEqual(result.Progression, &tc.override) || !reflect.DeepEqual(result.CurrentStats, baseline.CurrentStats) {
				t.Fatal("simulation metadata was lost or scanned stats changed")
			}
			if result.Damage == nil || len(result.Damage.Build) == 0 || !reflect.DeepEqual(result.Damage.Current, baseline.Damage.Current) {
				t.Fatal("simulation changed or lost the scanned damage comparison")
			}
			if tc.characterTier.Level > baseline.Character.Level &&
				result.Damage.Build[0].Factors.DefenseZone <= baseline.Damage.Build[0].Factors.DefenseZone {
				t.Fatal("the build damage did not use the projected character level")
			}
			if tc.override.Character != nil && tc.override.Arc != nil {
				if _, err := SaveOptimizationResult(dir, result); err != nil {
					t.Fatal(err)
				}
				saved, err := SavedOptimizationResult(dir, result.Character.CharacterID)
				if err != nil || saved == nil || !reflect.DeepEqual(saved.Progression, result.Progression) {
					t.Fatalf("saved build lost its progression: %+v, %v", saved, err)
				}
			}
		})
	}
	service.WeightOverrides = &WeightOverrides{Weights: weights}
	actual := run()
	if !reflect.DeepEqual(actual.CurrentStats, baseline.CurrentStats) || !reflect.DeepEqual(actual.Stats, baseline.Stats) || actual.Progression != nil {
		t.Fatal("simulation persisted into the next search")
	}
}

func TestPublicOptimizerRejectsInvalidProgression(t *testing.T) {
	dir, _ := writeProgressionTestAccount(t, 2)
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	for _, tc := range []struct {
		name, fork, code string
		override         ProgressionSimulation
	}{
		{"unsupported character pair", progressionTestForkID, "invalid_character_progression", ProgressionSimulation{Character: &Progression{Level: 60, Breakthrough: 0}}},
		{"unsupported Arc level", progressionTestForkID, "invalid_arc_progression", ProgressionSimulation{Arc: &Progression{Level: 999, Breakthrough: 3}}},
		{"unsupported Arc ascension", progressionTestForkID, "invalid_arc_progression", ProgressionSimulation{Arc: &Progression{Level: 50, Breakthrough: 999}}},
		{"no Arc selected", NoArcForkSelection, "invalid_arc_progression", ProgressionSimulation{Arc: &Progression{Level: 50, Breakthrough: 3}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service.WeightOverrides = &WeightOverrides{Progression: &tc.override, Weights: map[string]float64{"CritBase": 1}}
			_, err := service.OptimizeFlexibleProjectWithArc(context.Background(), dir, "zankou", true, "en", "score", nil, tc.fork)
			var classified *apperrors.Error
			if !errors.As(err, &classified) || classified.Code != tc.code {
				t.Fatalf("expected %s error, got %v", tc.code, err)
			}
		})
	}
}

func TestTeamPreviewReportsProgressionOfTheUnreservedArcCopy(t *testing.T) {
	dir, reservedID := writeProgressionTestAccount(t, 2)
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	service.ReservedArcIDs = map[string]bool{reservedID.Key(): true}
	preview, err := service.PreviewTeam(dir, "zankou", "en", progressionTestForkID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ActiveArcProgression == nil || *preview.ActiveArcProgression != (Progression{Level: 40, Breakthrough: 2}) {
		t.Fatalf("preview progression = %+v, want the unreserved level 40 Arc", preview.ActiveArcProgression)
	}
}
