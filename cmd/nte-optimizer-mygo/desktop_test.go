package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
)

func TestCharacterPriorityDragSearchAndActions(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.UI
	var persisted []int
	failNext := true
	var opened, built int
	tester := ui.NewTester(func() {
		ui.Current().SetTheme(applicationTheme())
		items := ui.NewSignalFunc([]app.WorkspaceCharacter{
			{CharacterID: 1, Name: "Alpha", Priority: 1, RecordedAwakeningLevels: []int{1, 3}},
			{CharacterID: 2, Name: "Bravo", Priority: 2},
			{CharacterID: 3, Name: "Charlie", Priority: 3},
		}, nil)
		charactersPage(catalog, items, ui.NewSignal(0), characterPageActions{
			save: func(ids []int) error {
				if failNext {
					failNext = false
					return errors.New("test priority save failure")
				}
				persisted = ids
				return nil
			},
			state: func(id int) { opened = id },
			build: func(id int) { built = id },
		})
	}, 1050, 720)
	defer tester.Close()

	awakening := labels["awakening_short"] + "1, " + labels["awakening_short"] + "3"
	detail, ok := tester.Find("· " + awakening)
	if !ok {
		t.Fatal("missing recorded awakenings")
	}
	tester.MoveTo(detail.Center())
	tester.Advance(time.Second)
	if tip := strings.ReplaceAll(labels["recorded_awakening_levels"], "{levels}", awakening); !tester.HasExactText(tip) {
		t.Fatalf("missing recorded awakenings tooltip %q: %v", tip, tester.Texts())
	}
	from, ok := tester.Find("Alpha")
	if !ok {
		t.Fatal("missing source row")
	}
	to, ok := tester.Find("Charlie")
	if !ok {
		t.Fatal("missing target row")
	}
	action, ok := tester.Find(labels["create_build"] + " · Alpha")
	if !ok {
		t.Fatal("missing row action")
	}
	tester.Drag(action.Center(), to.Center())
	if len(persisted) != 0 || built != 0 {
		t.Fatalf("drag from action changed priority to %v or opened build %d", persisted, built)
	}
	start, target := from.Center(), to.Center()
	tester.PressButton(start, 1, 1)
	tester.MoveTo(ui.Point{X: start.X + 12, Y: start.Y + 8})
	tester.MoveTo(target)
	tester.Frame()
	snapshotLayout(t, tester, "character-priority-drag.png")
	outside := ui.Point{X: 510, Y: 660}
	tester.MoveTo(outside)
	tester.ReleaseButton(outside, 1)
	if !failNext || len(persisted) != 0 {
		t.Fatal("releasing outside the roster attempted to save a priority change")
	}
	tester.Drag(from.Center(), to.Center())
	if len(persisted) != 0 {
		t.Fatalf("failed save changed the priority: %v", persisted)
	}
	if _, ok := tester.AccessByRole(ui.RoleAlert, labels["character_order_save_failed"]); !ok {
		t.Fatal("failed reorder did not expose a status")
	}
	if first, ok := tester.AccessByRole(ui.RoleButton, labels["move_up"]+" · Alpha"); !ok || !first.Disabled {
		t.Fatal("failed reorder moved the visible row")
	}
	from, ok = tester.Find("Alpha")
	if !ok {
		t.Fatal("failed save removed the original source")
	}
	to, ok = tester.Find("Charlie")
	if !ok {
		t.Fatal("failed save removed the original target")
	}
	tester.Drag(from.Center(), to.Center())
	if !reflect.DeepEqual(persisted, []int{2, 3, 1}) {
		t.Fatalf("drag saved %v", persisted)
	}
	if tester.HasExactText(labels["character_order_save_failed"]) {
		t.Fatal("successful retry left the error visible")
	}
	moveUp := labels["move_up"] + " · Alpha"
	if err := tester.Focus(moveUp); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if !reflect.DeepEqual(persisted, []int{2, 1, 3}) {
		t.Fatalf("move button saved %v", persisted)
	}
	access, ok := tester.AccessByRole(ui.RoleButton, moveUp)
	if !ok || !access.Focused {
		t.Fatal("priority change lost keyboard focus")
	}
	tester.Key(0, ui.KeyEnter)
	if !reflect.DeepEqual(persisted, []int{1, 2, 3}) {
		t.Fatalf("repeated keyboard move saved %v", persisted)
	}
	access, ok = tester.AccessByRole(ui.RoleButton, moveUp)
	if !ok || !access.Disabled {
		t.Fatal("top row still offered a move up")
	}

	if err := tester.Click(labels["search_character_placeholder"]); err != nil {
		t.Fatal(err)
	}
	tester.Type("BRAV")
	if !tester.HasExactText("Bravo") || tester.HasExactText("Alpha") {
		t.Fatalf("unexpected filtered view: %v", tester.Texts())
	}
	if err := tester.Click(labels["move_down"] + " · Bravo"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted, []int{1, 3, 2}) {
		t.Fatalf("filtered move did not include hidden characters: %v", persisted)
	}
	if err := tester.Click(labels["game_state"] + " · Bravo"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(labels["create_build"] + " · Bravo"); err != nil {
		t.Fatal(err)
	}
	if opened != 2 || built != 2 {
		t.Fatalf("routed to state %d, build %d", opened, built)
	}
}

func TestNativeCharacterRosterScrollsToTheLastAction(t *testing.T) {
	catalog, err := locale.LoadPresentation(filepath.Join("..", "..", "data"), "en")
	if err != nil {
		t.Fatal(err)
	}
	var opened int
	tester := ui.NewTester(func() {
		roster := make([]app.WorkspaceCharacter, 22)
		for index := range roster {
			id := index + 1
			roster[index] = app.WorkspaceCharacter{CharacterID: id, Name: "Character " + strconv.Itoa(id), Priority: id}
		}
		charactersPage(catalog, ui.NewSignalFunc(roster, nil), ui.NewSignal(0), characterPageActions{
			state: func(id int) { opened = id },
		})
	}, 900, 600)
	defer tester.Close()
	tester.Scroll(ui.Point{X: 880, Y: 430}, 0, 1700)
	for range 10 {
		tester.Frame()
	}
	if err := tester.Click(catalog.UI["game_state"] + " · Character 22"); err != nil {
		t.Fatal(err)
	}
	if opened != 22 {
		t.Fatalf("opened character %d, want 22", opened)
	}
}
