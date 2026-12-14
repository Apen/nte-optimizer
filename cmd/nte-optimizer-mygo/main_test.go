package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"strings"
	"sync"
	"sync/atomic"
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
)

func TestNativeOptimizationJourney(t *testing.T) {
	data := filepath.Join("..", "..", "data")
	catalog, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	service := app.OptimizerService{DataDir: data, Measure: true}
	profiles, err := service.Profiles()
	if err != nil {
		t.Fatal(err)
	}

	workspace, cleanup, err := demoWorkspace("../../internal/testdata/optimizer/native_demo_inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	character := decoded.Character{CharacterID: profiles[0].CharacterID, Name: "Synthetic character", Level: 1}
	snapshotPath := filepath.Join(workspace, "workspace", "account_snapshot.json")
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	var inventory nte.Inventory
	if err := json.Unmarshal(snapshot["inventory"], &inventory); err != nil {
		t.Fatal(err)
	}
	snapshot["state"], err = json.Marshal(decoded.State{Characters: []decoded.Character{character}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshotPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "fr", workspace: workspace, ctx: ctx, workers: &workers}
	native := ui.NewTester(p.desktop, 1010, 720)
	defer native.Close()
	labels := catalog.UI
	click := func(label string) {
		t.Helper()
		if err := native.Click(label); err != nil {
			t.Fatalf("%v: %v", err, native.Texts())
		}
	}
	scrollTo := func(label string) {
		t.Helper()
		for range 12 {
			if box, ok := native.Find(label); ok && box.Y > 110 && box.Y < 650 {
				return
			} else if ok {
				native.Scroll(ui.Point{X: 991, Y: 500}, 0, box.Y-460)
			} else {
				native.Scroll(ui.Point{X: 991, Y: 500}, 0, 360)
			}
			for range 6 {
				native.Frame()
			}
		}
	}
	top := func() {
		native.Scroll(ui.Point{X: 991, Y: 500}, 0, -2500)
		for range 8 {
			native.Frame()
		}
	}
	calculate := func(expectedConstraints string) {
		t.Helper()
		top()
		label := labels["find_best_build"]
		if native.HasExactText(labels["rerun_optimization"]) {
			label = labels["rerun_optimization"]
		}
		click(label)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			native.Frame()
			if native.HasExactText(labels["tab_equipment"]) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !native.HasExactText(labels["tab_equipment"]) {
			t.Fatalf("did not reach the native results: %v", native.Texts())
		}
		scrollTo(labels["calculation_log"])
		click(labels["calculation_log"])
		click(labels["copy"])
		text := native.Clipboard()
		for _, expected := range []string{"[result]", "[timing]", expectedConstraints} {
			if !strings.Contains(text, expected) {
				t.Fatalf("calculation log missing %q: %q", expected, text)
			}
		}
		click(labels["mygo_close"])
	}
	save := func() app.OptimizationResult {
		t.Helper()
		label := strings.ReplaceAll(labels["save_local_build"], "{number}", "1")
		scrollTo(label)
		click(label)
		saved, err := app.SavedOptimizationResult(workspace, character.CharacterID)
		if err != nil {
			t.Fatal(err)
		}
		return *saved
	}
	moduleLabel := strings.ReplaceAll(labels["module_label"], "{number}", "1")
	click(labels["nav_builds"])
	calculate("locked_modules=0 excluded=0")
	click(labels["nav_inventory"])
	click(labels["nav_modules"])
	click(labels["nav_builds"])
	if !native.HasExactText(labels["tab_equipment"]) || !native.HasExactText(labels["calculation_log"]) {
		t.Fatalf("navigation lost an unsaved calculation or its report: %v", native.Texts())
	}
	if !native.HasExactText(labels["objective_score"]) {
		t.Fatal("missing objective score")
	}
	snapshotLayout(t, native, "build-results-compact.png")
	scrollTo(labels["tab_equipment"])
	click(labels["tab_equipment"])
	scrollTo(moduleLabel)
	click(moduleLabel)
	initial := save()
	if len(initial.Modules) == 0 {
		t.Fatal("the initial build does not use any module")
	}
	selected := slices.IndexFunc(initial.Modules, func(entry app.OptimizationModule) bool {
		return slices.ContainsFunc(inventory.Modules, func(item nte.Module) bool {
			return item.Geometry == entry.Module.Geometry && item.LocalID != entry.Module.LocalID
		})
	})
	if selected < 0 {
		t.Fatal("the test build has no module with a replacement of the same shape")
	}
	moduleID := initial.Modules[selected].Module.LocalID
	containsModule := func(result app.OptimizationResult) bool {
		for _, entry := range result.Modules {
			if entry.Module.LocalID == moduleID {
				return true
			}
		}
		return false
	}
	lock := labels["lock"] + " · " + strings.ReplaceAll(labels["module_label"], "{number}", strconv.Itoa(selected+1))
	scrollTo(lock)
	click(lock)
	if item, ok := native.AccessByRole(ui.RoleButton, lock); !ok || !item.Checked {
		t.Fatalf("locking a module did not preserve the equipment view: %+v", item)
	}
	calculate("locked_modules=1 excluded=0")

	scrollTo(labels["tab_equipment"])
	click(labels["tab_equipment"])
	scrollTo(labels["locked_state"])
	if !native.HasExactText(labels["locked_state"]) {
		t.Fatalf("recalculation did not retain the locked module: %v", native.Texts())
	}
	locked := save()
	index := -1
	for i, entry := range locked.Modules {
		if entry.Module.LocalID == moduleID {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatal("the locked module is missing from the saved calculation")
	}
	module := strings.ReplaceAll(labels["module_label"], "{number}", strconv.Itoa(index+1))
	exclude := labels["exclude"] + " · " + module
	scrollTo(exclude)
	click(exclude)
	calculate("locked_modules=0 excluded=1")
	excluded := save()
	if containsModule(excluded) || slices.ContainsFunc(excluded.Alternatives, func(alternative app.OptimizationAlternative) bool {
		return containsModule(app.OptimizationResult{Modules: alternative.Modules})
	}) {
		t.Fatalf("the excluded module %q still appears in the results", moduleID)
	}
	top()
	click(labels["configuration"])
	click(labels["search_method"])
	click(labels["search_beta"])
	calculate("method=beta")

	top()
	click(labels["nav_account"])
	click(labels["language"])
	click(labels["language_en"])
	english, err := locale.LoadPresentation(data, "en")
	if err != nil {
		t.Fatal(err)
	}
	labels = english.UI
	if native.HasExactText(labels["tab_equipment"]) || native.HasExactText(labels["calculation_log"]) {
		t.Fatal("changing language kept the obsolete calculation")
	}
	if !native.HasExactText(labels["piece_constraints"]) || !native.HasExactText(labels["search_beta"]) {
		t.Fatal("changing language lost the search configuration")
	}
	calculate("method=beta")
	if localized := save(); containsModule(localized) {
		t.Fatal("the recalculation in English ignored the previous exclusion")
	}
}

func TestNativeStopKeepsAResultFromTheActiveSearch(t *testing.T) {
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
	workspace, cleanup, err := demoWorkspace("../../internal/testdata/optimizer/native_demo_inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	arrived, resume := make(chan struct{}), make(chan struct{})
	var arrivedOnce, resumeOnce sync.Once
	continueSearch := func() { resumeOnce.Do(func() { close(resume) }) }
	defer continueSearch()
	service.Progress = func(update optimizer.SearchProgress) {
		if update.Visited > 0 {
			arrivedOnce.Do(func() {
				close(arrived)
				<-resume
			})
		}
	}
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: workspace, ctx: ctx, workers: &workers}
	tester := ui.NewTester(func() { p.optimizerView(0, nil) }, 1180, 1000)
	defer tester.Close()
	labels := catalog.UI
	if err := tester.Click(labels["find_best_build"]); err != nil {
		t.Fatal(err)
	}
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the native calculation never reported progress")
	}
	if err := tester.Click(labels["stop_and_keep"]); err != nil {
		t.Fatalf("%v: %v", err, tester.Texts())
	}
	if !tester.HasExactText(labels["stop_loading"]) {
		t.Fatalf("stop state was not displayed: %v", tester.Texts())
	}
	continueSearch()
	deadline := time.Now().Add(5 * time.Second)
	for !tester.HasExactText(labels["tab_equipment"]) && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if !tester.HasExactText(labels["tab_equipment"]) || tester.HasExactText(labels["stop_loading"]) {
		t.Fatalf("stopping did not retain the result and clear the pending state: %v", tester.Texts())
	}
}

func TestNativeNavigationKeepsSearchAndLanguageDiscardsObsoleteResult(t *testing.T) {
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
	workspace, cleanup, err := demoWorkspace("../../internal/testdata/optimizer/native_demo_inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	first, second := make(chan struct{}), make(chan struct{})
	resumeFirst, resumeSecond := make(chan struct{}), make(chan struct{})
	var onceFirst, onceSecond, onceFinished sync.Once
	finished := make(chan struct{})
	releaseFirst := func() { onceFirst.Do(func() { close(resumeFirst) }) }
	releaseSecond := func() { onceSecond.Do(func() { close(resumeSecond) }) }
	defer releaseFirst()
	defer releaseSecond()
	var arrivals atomic.Int32
	service.Progress = func(update optimizer.SearchProgress) {
		if update.Visited == 0 {
			return
		}
		if arrivals.CompareAndSwap(0, 1) {
			close(first)
			<-resumeFirst
		} else if arrivals.CompareAndSwap(1, 2) {
			close(second)
			<-resumeSecond
		}
		if update.Finished {
			onceFinished.Do(func() { close(finished) })
		}
	}
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: "en", workspace: workspace, ctx: ctx, workers: &workers}
	tester := ui.NewTester(p.desktop, 1180, 1000)
	defer tester.Close()
	labels := catalog.UI
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	wait := func(ch <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			for range 3 {
				tester.Frame()
			}
			t.Fatalf("timed out waiting for %s: %v", what, tester.Texts())
		}
	}
	click(labels["nav_builds"])
	click(labels["find_best_build"])
	wait(first, "first calculation")
	click(labels["nav_modules"])
	click(labels["nav_builds"])
	if !tester.HasExactText(labels["stop_and_keep"]) {
		t.Fatal("leaving the Builds page canceled the calculation")
	}
	click(labels["language"])
	click(labels["language_fr"])
	french, err := locale.LoadPresentation(data, "fr")
	if err != nil {
		t.Fatal(err)
	}
	labels = french.UI
	click(labels["find_best_build"])
	wait(second, "replacement calculation")
	releaseFirst()
	wait(finished, "obsolete calculation to finish")
	tester.Frame()
	if !tester.HasExactText(labels["stop_and_keep"]) || tester.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("the obsolete calculation replaced the active search: %v", tester.Texts())
	}
	click(labels["nav_modules"])
	if _, ok := tester.AccessByRole(ui.RoleProgress, labels["search_best_build"]); ok {
		t.Fatal("the search progress bar remained accessible outside Builds")
	}
	releaseSecond()
	workersDone := make(chan struct{})
	go func() {
		workers.Wait()
		close(workersDone)
	}()
	wait(workersDone, "replacement calculation to finish in the background")
	tester.Frame()
	if len(tester.Announcements()) != 0 {
		t.Fatalf("the background search announced progress in the inventory: %v", tester.Announcements())
	}
	if !tester.HasExactText(labels["count_modules"]) || tester.HasExactText(labels["tab_equipment"]) {
		t.Fatalf("background completion replaced the inventory: %v", tester.Texts())
	}
	click(labels["nav_builds"])
	if !tester.HasExactText(labels["tab_equipment"]) || !tester.HasExactText(labels["calculation_log"]) || tester.HasExactText(labels["stop_and_keep"]) {
		t.Fatalf("returning to Builds did not show the completed calculation and its log: %v", tester.Texts())
	}
}

func TestNativeConsolePreviewFollowsThePlacementAndDismissesOutside(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	p := prototype{service: app.NewOptimizerService(filepath.Join("..", "..", "data")), catalog: catalog, lang: "en"}
	grid := optimizer.GridDefinition{Width: 4, Height: 1, Playable: []optimizer.Point{{X: 0}, {X: 1}, {X: 2}, {X: 3}}}
	solution := optimizer.Solution{Placements: []optimizer.Placement{
		{ModuleID: "placed", Cells: []optimizer.Point{{X: 0}, {X: 1}}},
		{ModuleID: "other", Cells: []optimizer.Point{{X: 2}}},
	}}
	modules := []app.OptimizationModule{
		{Module: nte.Module{LocalID: "other", MainStats: []nte.Stat{{PropertyID: "HPMaxAdd", Value: 200}}}},
		{Module: nte.Module{LocalID: "placed", Geometry: "H_2", GameItemID: "cell2_style1_1_Purple", MainStats: []nte.Stat{{PropertyID: "AtkUp", Value: .12}}, SubStats: []nte.Stat{{PropertyID: "CritBase", Value: .032, Percent: true}}}},
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		p.console(grid, solution, modules, nil, message.NewPrinter(language.English))
		ui.Button("Outside")
	}, 900, 600)
	defer tester.Close()
	preview := "12.0 %"
	button := strings.ReplaceAll(catalog.UI["module_label"], "{number}", "1")
	before, ok := tester.Find("Outside")
	if !ok {
		t.Fatal("missing outside button")
	}
	if err := tester.Hover(button); err != nil {
		t.Fatal(err)
	}
	if !tester.HasExactText(preview) {
		t.Fatalf("hover did not show the placed module: %v", tester.Texts())
	}
	if !tester.HasExactText(strings.ToUpper(catalog.UI["secondary_attributes_inactive"])) || !tester.HasExactText(catalog.Stats["CritBase"]) || !tester.HasExactText("3.2 %") {
		t.Fatalf("preview hid inactive substats: %v", tester.Texts())
	}
	if after, ok := tester.Find("Outside"); !ok || after != before {
		t.Fatal("preview moved the surrounding layout")
	}
	if err := tester.Click(button); err != nil {
		t.Fatal(err)
	}
	tester.MoveTo(ui.Point{X: 600, Y: 150})
	if !tester.HasExactText(preview) {
		t.Fatal("click did not keep the preview after the pointer moved")
	}
	if err := tester.Click(button); err != nil {
		t.Fatal(err)
	}
	tester.MoveTo(ui.Point{X: 600, Y: 150})
	if !tester.HasExactText(preview) {
		t.Fatal("clicking the same piece again cleared its pinned preview")
	}
	other := strings.ReplaceAll(catalog.UI["module_label"], "{number}", "2")
	if err := tester.Hover(other); err != nil {
		t.Fatal(err)
	}
	if tester.HasExactText(preview) || !tester.HasExactText("200") {
		t.Fatalf("hover did not temporarily switch the preview: %v", tester.Texts())
	}
	tester.MoveTo(ui.Point{X: 600, Y: 150})
	if !tester.HasExactText(preview) {
		t.Fatal("leaving the other module did not restore the pinned preview")
	}
	if err := tester.Click("Outside"); err != nil {
		t.Fatal(err)
	}
	if tester.HasExactText(preview) {
		t.Fatal("outside click left the pinned preview open")
	}
	if err := tester.Focus(button); err != nil {
		t.Fatal(err)
	}
	if !tester.HasExactText(preview) {
		t.Fatal("keyboard focus did not show the preview")
	}
	if !tester.HasExactText(button + " · " + catalog.Geometries["H_2"]) {
		t.Fatal("console preview did not display the localized shape")
	}
	tester.Key(0, ui.KeyEnter)
	if err := tester.Focus("Outside"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasExactText(preview) {
		t.Fatal("keyboard activation did not keep the preview after focus moved")
	}
	snapshotLayout(t, tester, "console-preview.png")
	tester.Key(0, ui.KeyEscape)
	if tester.HasExactText(preview) {
		t.Fatal("Escape did not dismiss the preview")
	}
	if err := tester.Click(button); err != nil {
		t.Fatal(err)
	}
	rect, ok := tester.Find(button)
	if !ok {
		t.Fatal("missing placed cell")
	}
	tester.ClickAt(ui.Point{X: rect.Center().X + 3*(rect.W+5), Y: rect.Center().Y})
	if tester.HasExactText(preview) {
		t.Fatal("clicking an empty cell did not dismiss the preview")
	}
}

func TestNativeSearchProgressReportsUnknownTotalAndPruning(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	title := catalog.UI["search_best_build"]
	var progress *ui.Signal[optimizer.SearchProgress]
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		progress = ui.NewSignal(optimizer.SearchProgress{})
		buildProgress(progress, catalog.UI, message.NewPrinter(language.English))
	}, 900, 600)
	defer tester.Close()
	expectBar := func(value float64) {
		t.Helper()
		bar, ok := tester.AccessByRole(ui.RoleProgress, title)
		if !ok || bar.Now != value {
			t.Fatalf("want progress %v, got %+v", value, bar)
		}
	}
	expectBar(-1)
	update := optimizer.SearchProgress{Visited: 100, Total: 250, Candidates: 9, Workers: 4, ElapsedMS: 2000}
	progress.Set(update)
	tester.Frame()
	expectBar(.4)
	if !tester.HasExactText(title) {
		t.Fatal("missing visible progress title")
	}
	counters := strings.NewReplacer("{workers}", "4", "{candidates}", "9", "{rate}", "50", "{pruned}", "0").Replace(catalog.UI["workers_candidates"])
	if !tester.HasExactText(counters) {
		t.Fatalf("missing progress counters: %v", tester.Texts())
	}
	snapshotLayout(t, tester, "search-progress.png")
	eta := strings.ReplaceAll(catalog.UI["no_cuts_eta"], "{eta}", "3 "+catalog.UI["second_short"])
	if !strings.Contains(strings.Join(tester.Texts(), " "), eta) {
		t.Fatalf("missing unpruned ETA: %v", tester.Texts())
	}
	update.Pruned = 15
	progress.Set(update)
	tester.Frame()
	if strings.Contains(strings.Join(tester.Texts(), " "), eta) {
		t.Fatal("ETA without pruning remained after branches were pruned")
	}
	update.Finished = true
	progress.Set(update)
	tester.Frame()
	expectBar(1)
}

func TestNativeOptimizationFailureExposesLogAndAllowsRetry(t *testing.T) {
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
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, workspace: t.TempDir(), catalog: catalog, lang: "en", ctx: ctx, workers: &workers}
	tester := ui.NewTester(func() { p.optimizerView(0, nil) }, 1250, 1550)
	defer tester.Close()
	labels := catalog.UI
	click := func(key string) {
		t.Helper()
		if err := tester.Click(labels[key]); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	for attempt := 1; attempt <= 2; attempt++ {
		click("find_best_build")
		deadline := time.Now().Add(4 * time.Second)
		for !tester.HasExactText(labels["optimization_failed"]) && time.Now().Before(deadline) {
			tester.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		if _, alert := tester.AccessByRole(ui.RoleAlert, labels["optimization_failed"]); !alert || tester.HasExactText(labels["tab_equipment"]) {
			t.Fatalf("attempt %d did not expose a failed calculation: %v", attempt, tester.Texts())
		}
		click("calculation_log")
		click("copy")
		if copied := tester.Clipboard(); !strings.Contains(copied, "[ERROR]") {
			t.Fatalf("attempt %d did not provide the error in the copied report: %q", attempt, copied)
		}
		if !tester.HasExactText(labels["copied"]) {
			t.Fatal("copying the calculation log did not show confirmation")
		}
		tester.Advance(1600 * time.Millisecond)
		if !tester.HasExactText(labels["copy"]) {
			t.Fatal("clipboard confirmation did not reset")
		}
		click("mygo_close")
	}
}
