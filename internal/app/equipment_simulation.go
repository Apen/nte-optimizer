package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/nte"
)

// Equipment projections use the same item definitions and curves as the scan.
type equipmentSimulationDefinition struct {
	Kind     string `json:"kind"`
	Quality  string `json:"quality"`
	MaxLevel int    `json:"max_level"`
	Grid     int    `json:"grid"`
}

type equipmentSimulationCatalog struct {
	Items  map[string]equipmentSimulationDefinition `json:"items"`
	Curves map[string][][2]float64                  `json:"curves"`
}

func (s OptimizerService) loadEquipmentSimulationCatalog() (equipmentSimulationCatalog, error) {
	var catalog equipmentSimulationCatalog
	err := readJSON(datafiles.New(s.DataDir).DecodeCatalog("equipment.json"), &catalog)
	return catalog, err
}

func (c equipmentSimulationCatalog) projectMainStats(stats []nte.Stat, definition equipmentSimulationDefinition, slot string) ([]nte.Stat, error) {
	projected := append([]nte.Stat(nil), stats...)
	for index, stat := range stats {
		key := stat.PropertyID + "_" + slot + "_ITEM_QUALITY_" + strings.ToUpper(definition.Quality)
		found := false
		for _, point := range c.Curves[key] {
			if point[0] == float64(definition.MaxLevel) && !math.IsNaN(point[1]) && !math.IsInf(point[1], 0) && point[1] > 0 {
				projected[index].Value = point[1]
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("equipment/decode.json: missing level %d value in curves[%q]", definition.MaxLevel, key)
		}
	}
	return projected, nil
}

// projectModule applies the catalog's max-level main stats and activates
// only the known substats. The module keeps its imported level and placement.
func (c equipmentSimulationCatalog) projectModule(module nte.Module) (nte.Module, error) {
	definition, ok := c.Items[module.GameItemID]
	if !ok || definition.Kind != "module" || definition.MaxLevel <= 0 || definition.Grid <= 0 {
		return nte.Module{}, fmt.Errorf("equipment/decode.json: missing module max_level or grid for item %q", module.GameItemID)
	}
	if module.Level >= definition.MaxLevel {
		return module, nil
	}
	if len(module.MainStats) == 0 {
		return nte.Module{}, fmt.Errorf("cannot simulate module item %q without main stats", module.GameItemID)
	}
	mainStats, err := c.projectMainStats(module.MainStats, definition, strconv.Itoa(definition.Grid))
	if err != nil {
		return nte.Module{}, err
	}
	module.MainStats = mainStats
	module.SimulatedMainStatLevel = definition.MaxLevel
	return module, nil
}

// simulateCartridgeMainStats projects only deterministic main stats. Unknown
// future substat rolls are never added, and the imported inventory stays intact.
func (s OptimizerService) simulateCartridgeMainStats(cartridges []nte.Cartridge) ([]nte.Cartridge, error) {
	catalog, err := s.loadEquipmentSimulationCatalog()
	if err != nil {
		return nil, err
	}
	projected := append([]nte.Cartridge(nil), cartridges...)
	for index, cartridge := range projected {
		definition, ok := catalog.Items[cartridge.GameItemID]
		if !ok || definition.Kind != "core" || definition.MaxLevel <= 0 {
			return nil, fmt.Errorf("equipment/decode.json: missing core max_level for item %q", cartridge.GameItemID)
		}
		if cartridge.Level >= definition.MaxLevel {
			continue
		}
		if len(cartridge.MainStats) == 0 {
			return nil, fmt.Errorf("cannot simulate cartridge without a main stat")
		}
		cartridge.MainStats, err = catalog.projectMainStats(cartridge.MainStats, definition, "Core")
		if err != nil {
			return nil, err
		}
		cartridge.SimulatedMainStatLevel = definition.MaxLevel
		projected[index] = cartridge
	}
	return projected, nil
}
