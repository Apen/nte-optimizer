package app

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"nte-optimizer/internal/nte"
)

func TestModuleSimulationChangesRankingAndPreservesCurrentStats(t *testing.T) {
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	profiles, err := service.loadCharacters()
	if err != nil {
		t.Fatal(err)
	}
	module := nte.Module{
		LocalID: "synthetic-module", GameItemID: "cell2_style1_1_Orange", Geometry: "H_2", Area: 2,
		EquippedCharacterID: profiles["zankou"].CharacterID,
		MainStats:           []nte.Stat{{PropertyID: "AtkAdd", Value: 8}},
		SubStats:            []nte.Stat{{PropertyID: "CritBase", Value: .03, Percent: true}},
	}
	input := nte.Inventory{Modules: []nte.Module{module}}
	service.WeightOverrides = &WeightOverrides{Weights: map[string]float64{"AtkAdd": 1, "CritBase": 1}}
	actual, err := service.Optimize(context.Background(), input, "zankou")
	if err != nil {
		t.Fatal(err)
	}
	service.WeightOverrides.SimulateModuleStats = true
	simulated, err := service.Optimize(context.Background(), input, "zankou")
	if err != nil {
		t.Fatal(err)
	}
	if len(simulated.Modules) != 1 {
		t.Fatalf("expected one projected module, got %d", len(simulated.Modules))
	}
	got := simulated.Modules[0].Module
	if got.Level != 0 || got.SimulatedMainStatLevel != 20 || got.MainStats[0].Value != 42 || !reflect.DeepEqual(got.ActiveSubStats(), module.SubStats) {
		t.Fatalf("unexpected module projection: %#v", got)
	}
	if stats := simulated.Stats.Sources["modules"]; stats["AtkAdd"] != 42 || stats["CritBase"] != .03 {
		t.Fatalf("build did not use projected stats: %v", stats)
	}
	if simulated.CurrentStats == nil {
		t.Fatal("missing current equipment comparison")
	}
	if stats := simulated.CurrentStats.Sources["modules"]; stats["AtkAdd"] != 8 || stats["CritBase"] != 0 {
		t.Fatalf("current equipment used projected stats: %v", stats)
	}
	if simulated.Solution.ModuleScore <= actual.Solution.ModuleScore || actual.Stats.Sources["modules"]["CritBase"] != 0 {
		t.Fatal("module projection did not change scoring as expected")
	}
	if input.Modules[0].MainStats[0].Value != 8 || input.Modules[0].SimulatedMainStatLevel != 0 || len(input.Modules[0].ActiveSubStats()) != 0 {
		t.Fatal("module simulation mutated the inventory")
	}
}

func TestModuleSimulationReportsMissingCurve(t *testing.T) {
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	catalog, err := service.loadEquipmentSimulationCatalog()
	if err != nil {
		t.Fatal(err)
	}
	_, err = catalog.projectModule(nte.Module{
		GameItemID: "cell2_style1_1_Orange",
		MainStats:  []nte.Stat{{PropertyID: "missing"}},
	})
	if err == nil || !strings.Contains(err.Error(), `curves["missing_2_ITEM_QUALITY_ORANGE"]`) {
		t.Fatalf("expected missing module curve error, got %v", err)
	}
}

func TestModuleSimulationSkipsIneligibleEquipment(t *testing.T) {
	service := NewOptimizerService(filepath.Join("..", "..", "data"))
	service.WeightOverrides = &WeightOverrides{
		SimulateModuleStats: true, ExcludeEquipped: true, Weights: map[string]float64{"AtkAdd": 1},
	}
	service.ExcludedModuleIDs = map[string]bool{"excluded": true}
	service.ReservedModuleIDs = map[string]bool{"reserved": true}
	inventory := nte.Inventory{Modules: []nte.Module{
		{LocalID: "eligible", GameItemID: "cell2_style1_1_Orange", Geometry: "H_2", Area: 2,
			MainStats: []nte.Stat{{PropertyID: "AtkAdd", Value: 8}}},
		{LocalID: "excluded", Geometry: "H_2", Area: 2},
		{LocalID: "reserved", Geometry: "H_2", Area: 2},
		{LocalID: "borrowed", Geometry: "H_2", Area: 2, EquippedCharacterID: 1004},
	}}

	result, err := service.Optimize(context.Background(), inventory, "zankou")
	if err != nil {
		t.Fatal(err)
	}
	if result.EligibleCandidates != 1 || result.ExcludedEquipped != 2 || len(result.Modules) != 1 {
		t.Fatalf("unexpected selection: %d eligible, %d excluded equipped, %d selected", result.EligibleCandidates, result.ExcludedEquipped, len(result.Modules))
	}
	if module := result.Modules[0].Module; module.LocalID != "eligible" || module.MainStats[0].Value != 42 {
		t.Fatalf("unexpected projected module: %#v", module)
	}
}
