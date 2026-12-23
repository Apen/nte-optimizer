package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

func TestNativeModuleInventoryCombinesFiltersAndOpensDetails(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	catalog.Geometries = map[string]string{"h": "Horizontal test", "v": "Vertical test"}
	catalog.Stats = map[string]string{"crit": "Critical Test", "attack": "Attack Test", "health": "Health Test"}
	equipment := app.EquipmentCatalog{Modules: []nte.Module{
		{LocalID: "plain", SetName: "Plain Module", Geometry: "h", MainStats: []nte.Stat{{PropertyID: "attack"}}, SubStats: []nte.Stat{{PropertyID: "health"}}},
		{LocalID: "crit", SetName: "Critical Module", Geometry: "h", MainStats: []nte.Stat{{PropertyID: "crit", Value: 0.1, Percent: true}}, SubStats: []nte.Stat{{PropertyID: "health"}}},
		{LocalID: "other", SetName: "Other Module", Geometry: "v", MainStats: []nte.Stat{{PropertyID: "crit"}}, SubStats: []nte.Stat{{PropertyID: "attack"}}},
	}}
	page := makeInventoryPage("modules", equipment, nil, catalog, nil, "en")
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		inventoryView(page, catalog, "", "en")
	}, 1000, 700)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v; view: %v", err, tester.Texts())
		}
	}
	assert := func(visible string, hidden ...string) {
		t.Helper()
		if !tester.HasExactText(visible) {
			t.Fatalf("missing %q in %v", visible, tester.Texts())
		}
		for _, label := range hidden {
			if tester.HasExactText(label) {
				t.Fatalf("unexpected %q in %v", label, tester.Texts())
			}
		}
	}
	click(labels["shape"])
	click("Horizontal test")
	assert("Critical Module", "Other Module")
	click(labels["main_attributes"])
	click("Critical Test")
	tester.Key(0, ui.KeyEscape)
	assert("Critical Module", "Plain Module", "Other Module")
	click(labels["secondary_attributes"])
	click("Health Test")
	tester.Key(0, ui.KeyEscape)
	assert("Critical Module", "Plain Module")
	snapshotLayout(t, tester, "inventory-filters.png")
	click(labels["inventory_view_list"])
	assert("Critical Module", "Plain Module", "Other Module")
	click(labels["inventory_view_cards"])
	search := strings.ReplaceAll(labels["search_collection"], "{title}", strings.ToLower(page.title))
	click(search)
	tester.Type("PLAIN")
	assert(strings.ReplaceAll(labels["no_search_result"], "{query}", labels["filters_active"]), "Critical Module")
	tester.Key(0, ui.KeyBackspace)
	for range 4 {
		tester.Key(0, ui.KeyBackspace)
	}
	click("Critical Module")
	assert("Critical Test · 10.00%")
	assert(labels["secondary_attributes_inactive"])
	assert(strings.ToUpper(labels["secondary_attributes_inactive"]))
	click(labels["mygo_close"])
	if _, ok := tester.Find(labels["mygo_close"]); ok {
		t.Fatal("inventory details remained open")
	}
	assert("Critical Module", "Plain Module", "Other Module")
	click(labels["remove_filter"] + " · Critical Test")
	assert("Plain Module", "Other Module")
	click(labels["main_attributes"])
	click("Critical Test")
	assert("Critical Module", "Plain Module", "Other Module")
}

func TestModuleInventoryShowsLocalizedGeometryOnce(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		t.Run(lang, func(t *testing.T) {
			catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), lang)
			if err != nil {
				t.Fatal(err)
			}
			shape := catalog.Geometries["H_3"]
			count := "3 " + catalog.UI["cells"]
			if !strings.Contains(shape, count) {
				t.Fatalf("fixture geometry does not describe the area: %q", shape)
			}
			gear := app.EquipmentCatalog{Modules: []nte.Module{
				{LocalID: "plain", Geometry: "H_3", Area: 3},
				{LocalID: "set", Geometry: "H_3", Area: 3, SetName: "Example Set"},
			}}
			for _, card := range makeInventoryPage("modules", gear, nil, catalog, nil, lang).cards {
				text := card.title + " " + strings.Join(card.meta, " ")
				if strings.Count(text, shape) != 1 || strings.Count(text, count) != 1 {
					t.Fatalf("geometry or area repeated or missing: %q", text)
				}
			}
		})
	}
}

func TestInventoryResourceOrderAndIconAlias(t *testing.T) {
	equipment := app.EquipmentCatalog{Resources: []decoded.Resource{
		{ItemID: "x1", Name: "Small", Quantity: 2},
		{ItemID: "x2", Name: "Large", Quantity: 1000},
	}}
	page := makeInventoryPage("resources", equipment, nil, locale.PresentationCatalog{}, map[string]string{"x2": "large-icon"}, "en")
	if len(page.cards) != 2 || page.cards[0].title != "Large" || page.cards[0].quantity != "1,000" || page.cards[0].asset != filepath.Join("resources", "large-icon.png") {
		t.Fatalf("unexpected resource cards: %+v", page.cards)
	}
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	page = makeInventoryPage("resources", equipment, nil, catalog, nil, "fr")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "fr") }, 900, 600)
	defer tester.Close()
	labels := catalog.UI
	search := strings.ReplaceAll(labels["search_collection"], "{title}", strings.ToLower(page.title))
	if err := tester.Click(search); err != nil {
		t.Fatal(err)
	}
	tester.Type("x1")
	if !tester.HasExactText("Small") || tester.HasExactText("Large") {
		t.Fatalf("first search showed the wrong resource: %v", tester.Texts())
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("x2")
	if !tester.HasExactText("Large") || tester.HasExactText("Small") {
		t.Fatalf("search with the same result count kept a stale card: %v", tester.Texts())
	}
	if tester.HasExactText("x2") {
		t.Fatal("resource card exposed a technical ID")
	}
}

func TestNativeEmptyInventoryDistinguishesSearchFromMissingItems(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	page := makeInventoryPage("cartridges", app.EquipmentCatalog{}, nil, catalog, nil, "fr")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "fr") }, 900, 600)
	defer tester.Close()
	if !tester.HasExactText(labels["no_imported_item"]) {
		t.Fatalf("missing empty collection message: %v", tester.Texts())
	}
	search := strings.ReplaceAll(labels["search_collection"], "{title}", strings.ToLower(page.title))
	if err := tester.Click(search); err != nil {
		t.Fatal(err)
	}
	tester.Type("obscur")
	expected := strings.ReplaceAll(labels["no_search_result"], "{query}", "obscur")
	if !tester.HasExactText(expected) || tester.HasExactText(labels["no_imported_item"]) {
		t.Fatalf("missing search feedback: %v", tester.Texts())
	}
}

func TestNativeArcInventoryPrefersLocalizedUpgradeEffect(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.ForkEffects = map[string]string{"test_arc_2": "Adds <lv>{0}</> power and {1} guard."}
	catalog.ForkEffectParameters = map[string][]decoded.ForkEffectParameter{
		"test_arc_2": {{Value: 3}},
	}
	equipment := app.EquipmentCatalog{Arcs: []app.EquipmentCatalogArc{{
		Weapon:                decoded.Weapon{ForkID: "test_arc", Name: "Test Arc", Star: 2, Description: "Raw scan text", EquippedCharacterID: 1036},
		EquippedCharacterName: "Scanned owner",
		CompatibleCharacters:  []app.ArcCompatibleCharacter{{CharacterID: 1036, Name: "Compatible character"}},
	}}}
	page := makeInventoryPage("arcs", equipment, nil, catalog, nil, "en")
	expected := "Adds 3 power and … guard." + string(rune(10)) + catalog.UI["effect_values_unresolved"]
	if got := page.cards[0].description; got != expected {
		t.Fatalf("description = %q, want %q", got, expected)
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		inventoryView(page, catalog, "", "en")
	}, 900, 600)
	defer tester.Close()
	search := strings.ReplaceAll(catalog.UI["search_collection"], "{title}", strings.ToLower(page.title))
	if err := tester.Click(search); err != nil {
		t.Fatal(err)
	}
	tester.Type("compatible character")
	preview, _, _ := strings.Cut(expected, "\n")
	if !tester.HasExactText(catalog.UI["arc_effect"]) || !tester.HasExactText(preview) || tester.HasExactText(expected) {
		t.Fatalf("Arc card did not display its effect: %v", tester.Texts())
	}
	snapshotLayout(t, tester, "arc-inventory-card.png")
	if err := tester.Focus(catalog.UI["inventory_arc_full_effect"] + " · Test Arc"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if !tester.HasExactText(expected) || !tester.HasExactText("Scanned owner") || tester.HasExactText("Raw scan text") {
		t.Fatalf("Arc details omitted the localized effect or owner: %v", tester.Texts())
	}
	snapshotLayout(t, tester, "arc-inventory-details.png")
}

func TestNativeCartridgeInventoryShowsBothSetTiers(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.SetEffects = map[string]string{"fixture_2": "Two-piece effect.", "fixture_4": "Four-piece effect."}
	equipment := app.EquipmentCatalog{Cartridges: []nte.Cartridge{{LocalID: "test", SetID: "fixture", SetName: "Test set", EquippedCharacterID: 1036}}}
	characters := []app.WorkspaceCharacter{{CharacterID: 1036, Name: "Scanned owner"}}
	page := makeInventoryPage("cartridges", equipment, characters, catalog, nil, "en")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "en") }, 900, 600)
	defer tester.Close()
	tiers := strings.Join([]string{"Two-piece effect.", "Four-piece effect."}, string(rune(10)))
	if tester.HasExactText(tiers) || !tester.HasExactText("Scanned owner") {
		t.Fatalf("cartridge card did not keep effects behind its details: %v", tester.Texts())
	}
	if err := tester.Click(catalog.UI["inventory_set_effects"]); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.AccessByRole(ui.RoleDialog, "Test set"); !ok || !tester.HasExactText(tiers) {
		t.Fatalf("cartridge details were incomplete: %v", tester.Texts())
	}
}

func TestNativeInventoryDistinguishesStatsWithTheSameLabel(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	first, second := "DefIgnore", "DefenseIgnoreBase"
	label := catalog.Stats[first]
	if label == "" || catalog.Stats[second] != label {
		t.Fatal("fixture requires two distinct properties with the same French label")
	}
	equipment := app.EquipmentCatalog{Modules: []nte.Module{
		{LocalID: "one", SetName: "Premier module", SubStats: []nte.Stat{{PropertyID: first}}},
		{LocalID: "two", SetName: "Deuxième module", SubStats: []nte.Stat{{PropertyID: second}}},
	}}
	page := makeInventoryPage("modules", equipment, nil, catalog, nil, "fr")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "fr") }, 900, 600)
	defer tester.Close()
	filter := catalog.UI["secondary_attributes"]
	if err := tester.Click(filter); err != nil {
		t.Fatal(err)
	}
	var options []ui.AccessInfo
	for _, element := range tester.AccessAll() {
		if element.Role == ui.RoleListItem && element.Name == label {
			options = append(options, element)
		}
	}
	if len(options) != 2 {
		t.Fatalf("want two options with the translated label, got %d: %v", len(options), tester.Texts())
	}
	tester.ClickAt(options[0].Bounds.Center())
	tester.Key(0, ui.KeyEscape)
	if !tester.HasExactText("Premier module") || tester.HasExactText("Deuxième module") {
		t.Fatalf("selecting one property matched the other: %v", tester.Texts())
	}
}

func TestNativeCartridgeFilterKeepsSetsWithTheSameNameSeparate(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	equipment := app.EquipmentCatalog{Cartridges: []nte.Cartridge{
		{LocalID: "one", SetID: "set-a", SetName: "Shared name", EquippedCharacterID: 1},
		{LocalID: "two", SetID: "set-b", SetName: "Shared name", EquippedCharacterID: 2},
	}}
	roster := []app.WorkspaceCharacter{{CharacterID: 1, Name: "First owner"}, {CharacterID: 2, Name: "Second owner"}}
	page := makeInventoryPage("cartridges", equipment, roster, catalog, nil, "en")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "en") }, 900, 600)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click(catalog.UI["set"])
	var options []ui.AccessInfo
	for _, element := range tester.AccessAll() {
		if element.Role == ui.RoleListItem && element.Name == "Shared name" {
			options = append(options, element)
		}
	}
	if len(options) != 2 {
		t.Fatalf("want two set options with the same name, got %d: %v", len(options), tester.Texts())
	}
	tester.ClickAt(options[1].Bounds.Center())
	if tester.HasExactText("First owner") || !tester.HasExactText("Second owner") {
		t.Fatalf("filter matched the wrong set: %v", tester.Texts())
	}
	click(catalog.UI["set"])
	click(catalog.UI["all"])
	if !tester.HasExactText("First owner") || !tester.HasExactText("Second owner") {
		t.Fatalf("clearing the set filter did not restore both cards: %v", tester.Texts())
	}
}

func TestNativeLargeInventoryScrollSearchAndOpenLastCard(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	const count = 1320
	items := make([]nte.Module, count)
	for i := range items {
		items[i] = nte.Module{
			LocalID: fmt.Sprintf("item-%04d", i+1), SetName: fmt.Sprintf("Module %04d", i+1), Geometry: "H_2",
			Level: 20, MainStats: []nte.Stat{{PropertyID: "AtkAdd", Value: float64(i + 1)}},
		}
	}
	page := makeInventoryPage("modules", app.EquipmentCatalog{Modules: items}, nil, catalog, nil, "en")
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "en") }, 900, 600)
	defer tester.Close()
	labels := catalog.UI
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	if !tester.HasExactText("Module 0001") || tester.HasExactText("Module 1320") {
		t.Fatal("the initial viewport did not virtualize the module list")
	}
	tester.Scroll(ui.Point{X: 780, Y: 430}, 0, 500000)
	for range 24 {
		tester.Frame()
	}
	click("Module 1320")
	if !tester.HasExactText(catalog.Stats["AtkAdd"] + " · 1,320.00") {
		t.Fatalf("the last card did not show its own stat: %v", tester.Texts())
	}
	click(labels["mygo_close"])
	search := strings.ReplaceAll(labels["search_collection"], "{title}", strings.ToLower(page.title))
	click(search)
	tester.Type("module 0001")
	if !tester.HasExactText("Module 0001") || tester.HasExactText("Module 1320") {
		t.Fatalf("filtering from the bottom did not return the match into view: %v", tester.Texts())
	}
	click("Module 0001")
	if !tester.HasExactText(catalog.Stats["AtkAdd"] + " · 1.00") {
		t.Fatal("filtered card kept stats from the previous selection")
	}
}

func TestNativeInventoryStatFiltersSupportMultipleRemovableValuesAtNarrowWidth(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	catalog.Stats = map[string]string{
		"crit":   "Critical chance",
		"attack": "Attack power",
		"health": "Maximum health",
	}
	page := makeInventoryPage("modules", app.EquipmentCatalog{Modules: []nte.Module{
		{LocalID: "full", SetName: "Full Match", MainStats: []nte.Stat{{PropertyID: "attack"}, {PropertyID: "crit"}, {PropertyID: "health"}}},
		{LocalID: "partial", SetName: "Partial Match", MainStats: []nte.Stat{{PropertyID: "attack"}, {PropertyID: "crit"}}},
	}}, nil, catalog, nil, "en")
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		inventoryView(page, catalog, "", "en")
	}, 600, 760)
	defer tester.Close()
	labels := catalog.UI
	filter := labels["main_attributes"]
	for _, name := range []string{"Attack power", "Critical chance", "Maximum health"} {
		if err := tester.Focus(filter); err != nil {
			t.Fatal(err)
		}
		tester.Key(0, ui.KeyEnter)
		if err := tester.Click(name); err != nil {
			t.Fatalf("%v: %v", err, tester.Texts())
		}
	}
	picker, ok := tester.AccessByRole(ui.RolePopUpButton, filter)
	if !ok || !picker.Disabled {
		t.Fatalf("all choices should exhaust the picker: %+v", picker)
	}
	if !tester.HasExactText("Full Match") || tester.HasExactText("Partial Match") {
		t.Fatalf("selected statistics did not combine: %v", tester.Texts())
	}
	remove := labels["remove_filter"] + " · Maximum health"
	button, ok := tester.AccessByRole(ui.RoleButton, remove)
	if !ok || button.Bounds.X < 0 || button.Bounds.X+button.Bounds.W > 600 {
		t.Fatalf("remove button is outside the window: %+v", button)
	}
	if button.Bounds.Y < picker.Bounds.Y+picker.Bounds.H {
		t.Fatalf("active filter overlaps the picker row: button=%+v picker=%+v", button.Bounds, picker.Bounds)
	}
	snapshotLayout(t, tester, "inventory-filters-narrow.png")
	if err := tester.Focus(remove); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if !tester.HasExactText("Partial Match") {
		t.Fatalf("removing a statistic did not restore the matching item: %v", tester.Texts())
	}
	picker, ok = tester.AccessByRole(ui.RolePopUpButton, filter)
	if !ok || picker.Disabled {
		t.Fatalf("removed filter was not available again: %+v", picker)
	}
}

func TestNativeArcRowsKeepLongEffectsInDetails(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	description := strings.Repeat("Long Arc effect that should remain readable across multiple lines. ", 12) + "Final effect line."
	page := inventoryPage{kind: "arcs", title: catalog.UI["nav_arcs"], cards: []inventoryCard{
		{key: "a", title: "First Arc", description: description},
		{key: "b", title: "Second Arc"},
		{key: "c", title: "Third Arc"},
	}}
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "en") }, 900, 850)
	defer tester.Close()
	assertRows := func(width int, following string) {
		t.Helper()
		tester.Resize(float32(width), 850)
		tester.Frame()
		effect, ok := tester.Find(description)
		next, nextOK := tester.Find(following)
		if !ok || !nextOK || effect.H > 25 || next.Y < effect.Y+effect.H {
			t.Fatalf("width %d: effect bounds %+v overlap next row %+v", width, effect, next)
		}
	}
	assertRows(900, "Third Arc")
	assertRows(570, "Second Arc")
	if err := tester.Click("First Arc"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.AccessByRole(ui.RoleDialog, "First Arc"); !ok || !tester.HasExactText(description) {
		t.Fatal("full Arc effect was not available in details")
	}
}

func TestNativeModuleInventoryRemembersView(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	page := inventoryPage{
		kind: "modules", title: catalog.UI["nav_modules"], insideDesktop: true,
		workspace: t.TempDir(), cards: []inventoryCard{{key: "module", title: "Test module"}},
	}
	open := func(page inventoryPage) *ui.Tester {
		return ui.NewTester(func() { inventoryView(page, catalog, "", "fr") }, 1200, 800)
	}
	check := func(view *ui.Tester, list bool) {
		t.Helper()
		if got := view.HasExactText(catalog.UI["inventory_owner"]); got != list {
			t.Fatalf("compact list visible = %t, want %t", got, list)
		}
	}

	first := open(page)
	check(first, true)
	if err := first.Click(catalog.UI["inventory_view_cards"]); err != nil {
		t.Fatal(err)
	}
	first.Close()

	second := open(page)
	check(second, false)
	if err := second.Click(catalog.UI["inventory_view_list"]); err != nil {
		t.Fatal(err)
	}
	second.Close()

	third := open(page)
	defer third.Close()
	check(third, true)
}

func TestNativeWideModuleInventoryKeepsThreeColumns(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	page := inventoryPage{kind: "modules", title: catalog.UI["nav_modules"], insideDesktop: true}
	for _, title := range []string{"First module", "Second module", "Third module", "Fourth module", "Fifth module"} {
		page.cards = append(page.cards, inventoryCard{key: title, title: title})
	}
	tester := ui.NewTester(func() { inventoryView(page, catalog, "", "en") }, 1900, 900)
	defer tester.Close()
	if !tester.HasExactText(catalog.UI["inventory_owner"]) {
		t.Fatal("the module inventory did not open with compact column headings")
	}
	if err := tester.Click(catalog.UI["inventory_view_cards"]); err != nil {
		t.Fatal(err)
	}
	card := func(title string) ui.Rect {
		t.Helper()
		value, ok := tester.AccessByRole(ui.RoleGroup, title)
		if !ok {
			t.Fatalf("missing %s", title)
		}
		return value.Bounds
	}
	first, second, third, fourth, fifth := card("First module"), card("Second module"), card("Third module"), card("Fourth module"), card("Fifth module")
	if first.Y != second.Y || first.Y != third.Y || first.X >= second.X || second.X >= third.X || fourth.X != first.X || fourth.Y <= first.Y || fifth.Y != fourth.Y || fourth.W != first.W || fifth.W != second.W || fifth.X != second.X {
		t.Fatalf("inventory did not wrap after the third column: %v %v %v %v %v", first, second, third, fourth, fifth)
	}
}
