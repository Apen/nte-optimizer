package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

func TestAccountBuffsShowsOnlyObservedAndActiveBonuses(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	level := 10
	stats := []nte.Stat{{PropertyID: "CritBase", Value: .012, Percent: true}}
	page := app.AccountBuffPage{
		DetectedFurnitureIDs: []string{"observed"},
		Furniture: []app.BuffOption{
			{ID: "observed", Level: 2, Stats: stats},
			{ID: "other", Level: 99, Stats: stats},
		},
		Characters: []app.BuffCharacter{
			{Name: "Active bond", BondBonusActive: true, BondLevel: &level, BondStats: stats},
			{Name: "Inactive bond", BondLevel: &level, BondStats: stats},
		},
		PukaTraining: &app.PukaTrainingBuff{Rank: 0, Stats: []nte.Stat{
			{PropertyID: "AtkAdd", Value: 87},
			{PropertyID: "DefAdd", Value: 8},
			{PropertyID: "HpAdd", Value: 20},
			{PropertyID: "CritBase", Value: .012, Percent: true},
		}},
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		accountBuffsView(&page, catalog, "en")
	}, 1000, 700)
	defer tester.Close()
	checkSections := func(wide bool) {
		t.Helper()
		furniture, a := tester.AccessByRole(ui.RoleHeading, catalog.UI["account_furniture"])
		puka, b := tester.AccessByRole(ui.RoleHeading, catalog.UI["account_puka_training"])
		trainingRegion, c := tester.AccessByRole(ui.RoleRegion, catalog.UI["account_puka_training"])
		bond, d := tester.AccessByRole(ui.RoleHeading, catalog.UI["account_bond"])
		if !a || !b || !c || !d || furniture.Bounds.X != bond.Bounds.X ||
			wide && (furniture.Bounds.Y != puka.Bounds.Y || furniture.Bounds.X >= puka.Bounds.X || bond.Bounds.Y >= trainingRegion.Bounds.Y+trainingRegion.Bounds.H) ||
			!wide && (furniture.Bounds.Y >= puka.Bounds.Y || furniture.Bounds.X != puka.Bounds.X || bond.Bounds.Y < trainingRegion.Bounds.Y+trainingRegion.Bounds.H) {
			t.Fatalf("unexpected section layout: furniture %v, Puka %v, bonds %v", furniture.Bounds, trainingRegion.Bounds, bond.Bounds)
		}
	}
	checkSections(false)
	tester.Resize(1440, 900)
	checkSections(true)
	for _, label := range []string{"Active bond", "Rank 0", "+1.2 %", "+87"} {
		if !tester.HasExactText(label) {
			t.Fatalf("missing %q: %v", label, tester.Texts())
		}
	}
	for _, label := range []string{"Inactive bond", catalog.UI["buff_puka_rank_missing"], catalog.UI["buff_no_furniture"], catalog.UI["buff_no_bond"]} {
		if tester.HasExactText(label) {
			t.Fatalf("unexpected %q", label)
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleRegion, catalog.UI["account_puka_training"]); !ok {
		t.Fatal("Puka information lacked a named section")
	}
	if heading, ok := tester.AccessByRole(ui.RoleHeading, "Rank 0"); !ok || heading.Level != 3 {
		t.Fatalf("Puka rank lacked a card heading: %+v", heading)
	}
	for _, element := range tester.AccessAll() {
		if element.Role == ui.RoleButton || element.Role == ui.RoleCheckBox || element.Role == ui.RoleTable {
			t.Fatalf("unexpected control on read-only account page: %+v", element)
		}
	}
	snapshotLayout(t, tester, "account-bonuses.png")
	if tester.HasText("99") {
		t.Fatal("unobserved furniture level was displayed")
	}
}

func TestAccountBuffsShowsMissingImportStates(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() { accountBuffsView(&app.AccountBuffPage{}, catalog, "fr") }, 1000, 700)
	defer tester.Close()
	for _, key := range []string{"buff_no_furniture", "buff_puka_rank_missing", "buff_no_bond"} {
		if !tester.HasExactText(catalog.UI[key]) {
			t.Fatalf("missing message %q: %v", key, tester.Texts())
		}
	}
}

func TestAccountBuffsLoadErrorKeepsThePageHeading(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "fr")
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() { accountBuffsView(nil, catalog, "fr") }, 900, 600)
	defer tester.Close()
	if _, ok := tester.AccessByRole(ui.RoleHeading, catalog.UI["nav_account_buffs"]); !ok {
		t.Fatal("load error removed the page heading")
	}
	if _, ok := tester.AccessByRole(ui.RoleAlert, catalog.UI["account_buffs_error"]); !ok {
		t.Fatal("load error was not exposed as an alert")
	}
}

func TestNativeAccountBuffCardsWrapWithoutChangingOrder(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"First bond", "Second bond", "Third bond", "Fourth bond"}
	page := app.AccountBuffPage{}
	for _, name := range names {
		page.Characters = append(page.Characters, app.BuffCharacter{
			Name: name, BondBonusActive: true, BondStats: []nte.Stat{{PropertyID: "AtkAdd", Value: 87}},
		})
	}
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		accountBuffsView(&page, catalog, "en")
	}, 1400, 780)
	defer tester.Close()
	heading := func(name string) ui.Rect {
		t.Helper()
		value, ok := tester.AccessByRole(ui.RoleHeading, name)
		if !ok {
			t.Fatalf("missing bond card heading %q: %v", name, tester.Texts())
		}
		return value.Bounds
	}
	if a, b, c, d := heading(names[0]), heading(names[1]), heading(names[2]), heading(names[3]); a.Y != b.Y || b.Y != c.Y || d.Y <= c.Y {
		t.Fatalf("wide layout did not present three cards per row: %v %v %v %v", a, b, c, d)
	}
	tester.Resize(670, 780)
	tester.Frame()
	if a, b, c, d := heading(names[0]), heading(names[1]), heading(names[2]), heading(names[3]); a.Y != b.Y || c.Y <= b.Y || d.Y != c.Y {
		t.Fatalf("narrow layout did not wrap the bond cards: %v %v %v", a, b, c)
	}
	snapshotLayout(t, tester, "account-bonds-compact.png")
}
