package app

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
)

func TestUnsupportedLocalBuildSchemaPreservesFile(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 1036}}}
	if err := writeAccountData(dir, nte.Inventory{}, state); err != nil {
		t.Fatal(err)
	}
	path := workspaceFile(dir, "local_builds.json")
	before := []byte(`{"schema_version":2,"priority":[1036],"builds":{},"future":{"sentinel":true}}`)
	if err := os.WriteFile(path, before, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, action := range map[string]func() error{
		"priority": func() error { _, err := SaveCharacterPriority(dir, []int{1036}); return err },
		"result": func() error {
			_, err := SaveOptimizationResult(dir, OptimizationResult{Character: &state.Characters[0]})
			return err
		},
		"reservations": func() error { _, _, _, err := HigherPriorityReservationsWithArcs(dir, 1036); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := action(); err == nil || !strings.Contains(err.Error(), "unsupported local builds schema version 2") {
				t.Fatalf("expected schema rejection, got %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("newer workspace changed: %s (%v)", after, err)
			}
		})
	}
}

func TestLegacyLocalBuildWithoutVersionIsAccepted(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	if err := writeAccountData(dir, nte.Inventory{}, decoded.State{Characters: []decoded.Character{{CharacterID: 1036}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workspaceFile(dir, "local_builds.json"), []byte(`{"priority":[1036],"builds":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := SaveCharacterPriority(dir, []int{1036})
	if err != nil || state.SchemaVersion != localBuildSchemaVersion {
		t.Fatalf("legacy workspace was not saved as current schema: %+v (%v)", state, err)
	}
}

func TestSaveBuildValidatesImportedCharacterAndGear(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	inventory := nte.Inventory{
		Modules:    []nte.Module{{LocalID: "module"}},
		Cartridges: []nte.Cartridge{{LocalID: "cartridge"}},
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 1036}}}
	if err := writeAccountData(dir, inventory, state); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		characterID int
		modules     []string
		cartridge   string
		arc         string
	}{
		{"character", 1003, []string{"module"}, "cartridge", ""},
		{"unknown module", 1036, []string{"missing"}, "cartridge", ""},
		{"duplicate module", 1036, []string{"module", "module"}, "cartridge", ""},
		{"cartridge", 1036, []string{"module"}, "missing", ""},
		{"arc", 1036, []string{"module"}, "cartridge", "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SaveLocalBuild(dir, "test", tc.characterID, tc.modules, tc.cartridge, nil, tc.arc); err == nil {
				t.Fatal("saved a build containing invalid account references")
			}
			if _, err := os.Stat(workspaceFile(dir, "local_builds.json")); !os.IsNotExist(err) {
				t.Fatalf("rejected save wrote a workspace file: %v", err)
			}
		})
	}
	builds, err := SaveLocalBuild(dir, "test", 1036, []string{"module"}, "cartridge", nil)
	if err != nil || builds.Builds["1036"].CartridgeID != "cartridge" {
		t.Fatalf("valid build was not saved: %+v (%v)", builds, err)
	}
}

func TestFailedDetailedSavePreservesPreviousBuild(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 1036}}}
	if err := writeAccountData(dir, nte.Inventory{}, state); err != nil {
		t.Fatal(err)
	}
	result := OptimizationResult{Character: &state.Characters[0], ProfileID: "zankou", Stats: optimizer.StatSummary{Derived: map[string]float64{"AtkFinal": 100}}}
	for _, previous := range []bool{false, true} {
		var before []byte
		if previous {
			if _, err := SaveOptimizationResult(dir, result); err != nil {
				t.Fatal(err)
			}
			before, _ = os.ReadFile(workspaceFile(dir, "local_builds.json"))
		}
		invalid := result
		invalid.Solution.Score = math.NaN()
		if _, err := SaveOptimizationResult(dir, invalid); err == nil {
			t.Fatal("accepted invalid result")
		}
		after, err := os.ReadFile(workspaceFile(dir, "local_builds.json"))
		if previous && (err != nil || !bytes.Equal(before, after)) {
			t.Fatal("failed save changed the previous complete result")
		}
		if !previous && !os.IsNotExist(err) {
			t.Fatal("failed first save created a partial build")
		}
	}
}

func TestWorkspaceOmitsSavedResultTree(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 1036}}}
	if err := writeAccountData(dir, nte.Inventory{}, state); err != nil {
		t.Fatal(err)
	}
	result := OptimizationResult{Character: &state.Characters[0], ProfileID: "zankou", Stats: optimizer.StatSummary{Derived: map[string]float64{"AtkFinal": 100}}}
	if _, err := SaveOptimizationResult(dir, result); err != nil {
		t.Fatal(err)
	}
	workspace, err := LoadBuildWorkspace(dir, filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(workspace)
	if err != nil || bytes.Contains(data, []byte(`"result"`)) {
		t.Fatalf("workspace leaked result tree: %s %v", data, err)
	}
	saved, err := SavedOptimizationResult(dir, 1036)
	if err != nil || saved.Stats.Derived["AtkFinal"] != 100 {
		t.Fatalf("lost saved detail: %+v %v", saved, err)
	}
}

func TestLocalBuildsPreservePriorityAndReservations(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 20, Name: "Second"}, {CharacterID: 10, Name: "First"}}}
	if err := writeJSON(workspaceFile(dir, "decoded_state.json"), state); err != nil {
		t.Fatal(err)
	}
	inv := nte.Inventory{Modules: []nte.Module{{LocalID: "m1"}, {LocalID: "m2"}}, Cartridges: []nte.Cartridge{{LocalID: "c1"}}}
	if err := writeJSON(workspaceFile(dir, "inventory.json"), inv); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCharacterPriority(dir, []int{10, 20}); err != nil {
		t.Fatal(err)
	}
	beforeModules, beforeCartridges, err := HigherPriorityReservations(dir, 20)
	if err != nil || len(beforeModules) != 0 || len(beforeCartridges) != 0 {
		t.Fatalf("unexpected reservations before saving: %v %v %v", beforeModules, beforeCartridges, err)
	}
	result := OptimizationResult{
		Character: &state.Characters[1],
		ProfileID: "first",
		Modules:   []OptimizationModule{{Module: inv.Modules[0]}},
		Cartridge: &inv.Cartridges[0],
	}
	if _, err := SaveOptimizationResult(dir, result); err != nil {
		t.Fatal(err)
	}
	modules, cartridges, err := HigherPriorityReservations(dir, 20)
	if err != nil {
		t.Fatal(err)
	}
	if !modules["m1"] || !cartridges["c1"] {
		t.Fatalf("missing reservations: %#v %#v", modules, cartridges)
	}
	imported, _, loaded, err := loadAccountData(dir)
	if err != nil || !loaded || imported.Modules[0].EquippedCharacterID != 0 || imported.Cartridges[0].EquippedCharacterID != 0 {
		t.Fatal("saving a build changed or invalidated imported equipment")
	}
	modules, _, err = HigherPriorityReservations(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(modules) != 0 {
		t.Fatalf("rank one should have no reservations: %#v", modules)
	}
	if _, err := os.Stat(workspaceFile(dir, "local_builds.json")); err != nil {
		t.Fatal(err)
	}
}

func TestHigherPriorityReservationsIncludeCurrentEquipmentWithoutSavedBuild(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	state := decoded.State{Characters: []decoded.Character{{CharacterID: 20, Name: "Second"}, {CharacterID: 10, Name: "First"}}}
	if err := writeJSON(workspaceFile(dir, "decoded_state.json"), state); err != nil {
		t.Fatal(err)
	}
	inv := nte.Inventory{
		Modules: []nte.Module{
			{LocalID: "worn-module", EquippedCharacterID: 10},
			{LocalID: "free-module"},
		},
		Cartridges: []nte.Cartridge{
			{LocalID: "worn-cartridge", EquippedCharacterID: 10},
			{LocalID: "free-cartridge"},
		},
	}
	if err := writeJSON(workspaceFile(dir, "inventory.json"), inv); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCharacterPriority(dir, []int{10, 20}); err != nil {
		t.Fatal(err)
	}

	modules, cartridges, err := HigherPriorityReservations(dir, 20)
	if err != nil {
		t.Fatal(err)
	}
	if !modules["worn-module"] || !cartridges["worn-cartridge"] {
		t.Fatalf("current equipment of higher-priority character was not reserved: %#v %#v", modules, cartridges)
	}
	if modules["free-module"] || cartridges["free-cartridge"] {
		t.Fatalf("free equipment was incorrectly reserved: %#v %#v", modules, cartridges)
	}
}

func TestCleanCharacterNameRemovesLocaleCategory(t *testing.T) {
	for input, expected := range map[string]string{
		"Personnage·Zankou": "Zankou",
		"Character·Zankou":  "Zankou",
		"Zankou":            "Zankou",
	} {
		if actual := cleanCharacterName(input); actual != expected {
			t.Fatalf("cleanCharacterName(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestLoadBuildWorkspaceAllowsFirstLaunch(t *testing.T) {
	workspace, err := LoadBuildWorkspace(t.TempDir(), t.TempDir(), "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Characters) != 0 {
		t.Fatalf("first-launch workspace contains characters: %#v", workspace)
	}
}

func TestLoadBuildWorkspaceRejectsBuildsWithoutAccountState(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(workspaceFile(dir, "local_builds.json"), LocalBuildState{SchemaVersion: 1, Builds: map[string]LocalBuild{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBuildWorkspace(dir, t.TempDir(), "fr"); err == nil {
		t.Fatal("local builds without decoded account state were accepted")
	}
}

func TestSavedBuildKeepsCompleteOptimizationResult(t *testing.T) {
	dir := t.TempDir()
	if err := ensureWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	character := decoded.Character{CharacterID: 1036, Name: "Zankou"}
	if err := writeJSON(workspaceFile(dir, "decoded_state.json"), decoded.State{Characters: []decoded.Character{character}}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(workspaceFile(dir, "inventory.json"), nte.Inventory{Modules: []nte.Module{{LocalID: "m1"}}, Cartridges: []nte.Cartridge{{LocalID: "c1"}}}); err != nil {
		t.Fatal(err)
	}
	result := OptimizationResult{ProfileID: "zankou", Character: &character, Modules: []OptimizationModule{{Module: nte.Module{LocalID: "m1"}}}, Cartridge: &nte.Cartridge{LocalID: "c1"}}
	result.Solution.Score = 12.34
	if _, err := SaveOptimizationResult(dir, result); err != nil {
		t.Fatal(err)
	}
	loaded, err := SavedOptimizationResult(dir, 1036)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ProfileID != "zankou" || loaded.Solution.Score != 12.34 || len(loaded.Modules) != 1 {
		t.Fatalf("saved result was not preserved: %#v", loaded)
	}
}
