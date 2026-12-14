package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/target"
)

func TestNativeRootPrefersPortableDataToWorkingDirectory(t *testing.T) {
	setup := func(root string) {
		t.Helper()
		layout := datafiles.New(filepath.Join(root, "data"))
		if err := os.MkdirAll(layout.TargetsDir(), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(layout.Config()), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(layout.Config(), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	portable, working := t.TempDir(), t.TempDir()
	setup(portable)
	setup(working)
	root, err := findNativeRoot("", filepath.Join(portable, "nte-optimizer.exe"), working)
	if err != nil || root != portable {
		t.Fatalf("portable root = %q, err = %v", root, err)
	}
	root, err = findNativeRoot(working, filepath.Join(portable, "nte-optimizer.exe"), working)
	if err != nil || root != working {
		t.Fatalf("explicit root = %q, err = %v", root, err)
	}
}

func TestNativeWorkspacePrefersTheClassicProfile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	classic := filepath.Join(base, "NTE Optimizer")
	trial := filepath.Join(base, "NTE Optimizer MyGo")
	check := func(want string) {
		t.Helper()
		root, err := persistentWorkspace()
		if err != nil || root != want {
			t.Fatalf("workspace = %q, want %q; error = %v", root, want, err)
		}
	}
	check(classic)
	if err := os.Mkdir(trial, 0700); err != nil {
		t.Fatal(err)
	}
	check(trial)
	if err := os.Mkdir(classic, 0700); err != nil {
		t.Fatal(err)
	}
	check(classic)
}
func TestNativeOpensCopiedAccountWithoutChangingOriginalProfile(t *testing.T) {
	const inventory = `{"schema_version":1,"modules":[{"local_id":"test-module","geometry":"H_2","level":20}],"cartridges":[]}`
	const state = `{"characters":[{"characterId":1036,"name":"Zankou"},{"characterId":1004,"name":"Lacrimosa"}]}`
	t.Run("legacy pair", func(t *testing.T) {
		checkCopiedWorkspace(t, map[string]string{"inventory.json": inventory, "decoded_state.json": state})
	})
	t.Run("account snapshot", func(t *testing.T) {
		checkCopiedWorkspace(t, map[string]string{"account_snapshot.json": `{"schema_version":1,"inventory":` + inventory + `,"state":` + state + `}`})
	})
}

func checkCopiedWorkspace(t *testing.T, files map[string]string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	source := filepath.Join(base, "NTE Optimizer")
	destination := filepath.Join(base, "NTE Optimizer MyGo")
	sourceDir := filepath.Join(source, "workspace")
	copyDir := filepath.Join(destination, "workspace")
	for _, dir := range []string{sourceDir, copyDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, payload := range files {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.SaveCharacterPriority(source, []int{1036, 1004}); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join("..", "..", "data")
	service := app.NewOptimizerService(data)
	defaults, err := app.PrepareSavedOptimization(service, source, "", "zankou")
	if err != nil {
		t.Fatal(err)
	}
	defaults.Weights.Goals = map[string]app.SavedGoalSettings{"CritBase": {Target: .61}}
	if _, err := app.SaveProfileSettings(source, "zankou", defaults.Weights); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveOptimizationResult(source, app.OptimizationResult{
		ProfileID: "zankou", Character: &decoded.Character{CharacterID: 1036, Name: "Zankou"},
		Modules: []app.OptimizationModule{{Module: nte.Module{LocalID: "test-module", Geometry: "H_2", Level: 20}}},
		Goals:   []target.GoalProgress{{Goal: target.Goal{Label: "Saved comparison value", PropertyID: "test_saved_value"}, Current: 1234}},
	}); err != nil {
		t.Fatal(err)
	}
	originals := make(map[string][]byte)
	filesToCopy := []string{"local_builds.json", "strategy_overrides.json"}
	for name := range files {
		filesToCopy = append(filesToCopy, name)
	}
	for _, name := range filesToCopy {
		raw, err := os.ReadFile(filepath.Join(sourceDir, name))
		if err != nil {
			t.Fatal(err)
		}
		originals[name] = raw
		if err := os.WriteFile(filepath.Join(copyDir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}

	catalog, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: destination, ctx: ctx, workers: &workers}
	tester := ui.NewTester(func() {
		p.desktopLanguage(ui.NewSignal("characters"), ui.NewSignal(0), ui.NewSignal(0), newImportModel(app.AccountImportSummary{}), func(string) {})
	}, 1180, 1300)
	defer tester.Close()
	if err := tester.Click(catalog.UI["reorder_characters"]); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(catalog.UI["move_up"] + " · Lacrimosa"); err != nil {
		t.Fatalf("%v: %v", err, tester.Texts())
	}
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	labels := catalog.UI
	click(labels["view_build"] + " · Zankou")
	if !tester.HasExactText("Saved comparison value") || !tester.HasExactText("1,234") {
		t.Fatalf("the copied build did not reopen: %v", tester.Texts())
	}
	click(labels["configuration"])
	click(labels["build_stat_preferences"])
	targetLabel := labels["objective_label"] + " " + catalog.Stats["CritBase"]
	field, ok := tester.AccessByRole(ui.RoleTextField, targetLabel)
	targetValue, valueErr := strconv.ParseFloat(field.Value, 64)
	if !ok || valueErr != nil || targetValue != 61 {
		t.Fatalf("the copied objective was not restored: %+v", field)
	}
	rect, ok := tester.Find(targetLabel)
	if !ok {
		t.Fatal("missing copied objective input")
	}
	tester.ClickAt(ui.Point{X: rect.X + 12, Y: rect.Center().Y})
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("64")
	tester.Key(0, ui.KeyEnter)
	click(labels["nav_characters"])
	updated, err := app.LoadStrategyOverrides(destination)
	if err != nil || updated.Profiles["zankou"].Goals["CritBase"].Target != .64 {
		t.Fatalf("updated objective was not saved to the copy: %v", err)
	}
	for name, payload := range originals {
		got, err := os.ReadFile(filepath.Join(sourceDir, name))
		if err != nil || string(got) != string(payload) {
			t.Fatalf("original profile file %s changed: %v", name, err)
		}
	}
	for _, expected := range []struct {
		root string
		id   int
	}{{source, 1036}, {destination, 1004}} {
		state, err := app.LoadBuildWorkspace(expected.root, data, "en")
		if err != nil || len(state.Characters) != 2 || state.Characters[0].CharacterID != expected.id {
			t.Fatalf("unexpected roster after editing the copy: %+v, %v", state.Characters, err)
		}
		for name, payload := range files {
			got, err := os.ReadFile(filepath.Join(expected.root, "workspace", name))
			if err != nil || string(got) != payload {
				t.Fatalf("account file %s changed: %v", name, err)
			}
		}
	}
}
