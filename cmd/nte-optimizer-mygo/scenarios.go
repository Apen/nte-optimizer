package main

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
)

func (p prototype) teamSetup(activeID int, characters []app.WorkspaceCharacter, arcs []app.EquipmentCatalogArc, initial []app.TeamAlly, busy *ui.Signal[bool], changed func([]app.TeamAlly), details func()) {
	t := p.catalog.UI
	activeIndex := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == activeID })
	if activeIndex < 0 {
		return
	}
	allies := ui.NewSignalFunc(slices.Clone(initial), slices.Equal[[]app.TeamAlly])
	open := ui.NewSignal(false)
	picking := ui.NewSignal(-1)
	disclosure := ui.CollapsibleBase(open)
	disclosure.Trigger.Label(t["team_setup"]).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8), s.Radius(6), s.Background(s.Palette.Surface)).Children(func() {
		ui.Text(func() string {
			if open.Get() {
				return "⌄"
			}
			return "›"
		})
		ui.Text(t["team_setup"]).Style(s.FontWeight(s.Bold))
		ui.Text(func() string { return strconv.Itoa(len(allies.Get())) + "/3" }).Style(s.TextColor(s.Palette.TextMuted))
	})
	disclosure.Panel(func(panel ui.Element) {
		panel.Style(s.Padding(5, 0), s.Width(s.Fill))
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			teamSlot(func() {
				ui.Text(t["team_active_badge"]).Style(s.TextColor(s.Hex("#f9a8d4")))
				p.gameImage(assetFile("characters", strconv.Itoa(activeID)), characters[activeIndex].Name, 36, 36, false)
				ui.Text(characters[activeIndex].Name).Style(s.FontWeight(s.Bold))
			})
			for slot := range 3 {
				ui.Dynamic(func() {
					members := allies.Get()
					available := availableAllies(activeID, slot, characters, members)
					choice := t["team_no_ally"]
					var character *app.WorkspaceCharacter
					if slot < len(members) {
						if i := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == members[slot].CharacterID }); i >= 0 {
							character = &characters[i]
							choice = character.Name
						}
					}
					label := strings.ReplaceAll(t["team_ally"], "{number}", strconv.Itoa(slot+1))
					teamSlot(func() {
						ui.Text(label)
						ui.Button(choice).Label(label).Disabled(func() bool { return busy.Get() || slot > len(members) || (character == nil && len(available) == 0) }).OnClick(func() { picking.Set(slot) })
						if character != nil {
							p.gameImage(assetFile("characters", strconv.Itoa(character.CharacterID)), character.Name, 36, 36, false)
							gear := character.TeamGear
							gearLabel := "team_scanned_gear"
							if gear.Saved {
								gearLabel = "team_saved_gear"
							}
							ui.Text(t[gearLabel]).Style(s.TextColor(s.Palette.TextMuted))
							if i := slices.IndexFunc(arcs, func(arc app.EquipmentCatalogArc) bool { return arc.ID.Key() == gear.ArcID }); i >= 0 {
								arc := arcs[i]
								ui.Text(firstLabel(arc.Name, arc.ForkID) + " · ★" + strconv.Itoa(arc.Star))
							} else {
								ui.Text(t["no_arc"])
							}
							if gear.SetName != "" {
								ui.Text(gear.SetName + " · " + strings.ReplaceAll(t["team_set_pieces"], "{count}", strconv.Itoa(gear.SetPieces)))
							} else {
								ui.Text(t["team_no_set"])
							}
						}
					})
				})
			}
		})
		details()
	})
	// A nullable slot lets DialogFor close the popup from Escape and the backdrop.
	dialogSlot := ui.NewSignal[*int](nil)
	ui.Watch(picking.Get, func(slot, _ int) {
		if slot < 0 {
			dialogSlot.Set(nil)
		} else {
			dialogSlot.Set(&slot)
		}
	})
	ui.Watch(dialogSlot.Get, func(slot, _ *int) {
		if slot == nil {
			picking.Set(-1)
		}
	})
	ui.DialogFor(dialogSlot, func(slot *int, panel ui.Element) {
		index := *slot
		members := allies.Peek()
		options := availableAllies(activeID, index, characters, members)
		query := ui.NewSignal("")
		choose := func(id int) {
			next := slices.Clone(members)
			switch {
			case id == 0 && index < len(next):
				next = slices.Delete(next, index, index+1)
			case id != 0 && index < len(next):
				next[index] = app.TeamAlly{CharacterID: id}
			case id != 0 && index == len(next):
				next = append(next, app.TeamAlly{CharacterID: id})
			default:
				return
			}
			allies.Set(next)
			changed(next)
			picking.Set(-1)
		}
		title := strings.ReplaceAll(t["team_ally"], "{number}", strconv.Itoa(index+1))
		panel.Label(title).Style(s.Width(490), s.Padding(18), s.Gap(10)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
			ui.TextInput(query).Placeholder(t["team_search_allies"]).Label(t["team_search_allies"]).AutoFocus()
			ui.ScrollView().Style(s.Height(270)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Dynamic(func() {
						needle := strings.ToLower(strings.TrimSpace(query.Get()))
						for _, item := range options {
							if strings.Contains(strings.ToLower(item.Name), needle) {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									p.gameImage(assetFile("characters", strconv.Itoa(item.CharacterID)), item.Name, 30, 30, false)
									button := ui.Button(item.Name).Style(s.Grow(1)).OnClick(func() { choose(item.CharacterID) })
									if index < len(members) && members[index].CharacterID == item.CharacterID {
										button.Selected(true).Style(s.BorderColor(s.Palette.Accent))
									}
								})
							}
						}
					})
				})
			})
			if index < len(members) {
				ui.Button(t["team_no_ally"]).OnClick(func() { choose(0) })
			}
		})
	})
}

func teamSlot(content func()) {
	ui.Column().Style(s.Grow(1), s.MinWidth(145), s.Padding(10), s.Gap(5), s.Radius(8), s.Background(s.Hex("#202632"))).Children(content)
}

func availableAllies(activeID, slot int, characters []app.WorkspaceCharacter, allies []app.TeamAlly) []app.WorkspaceCharacter {
	result := make([]app.WorkspaceCharacter, 0, len(characters))
	for _, character := range characters {
		if character.CharacterID == activeID {
			continue
		}
		index := slices.IndexFunc(allies, func(ally app.TeamAlly) bool { return ally.CharacterID == character.CharacterID })
		if index < 0 || index == slot {
			result = append(result, character)
		}
	}
	return result
}

func progressionInputs(label string, scanned app.Progression, initial *app.Progression, t map[string]string, busy *ui.Signal[bool], change func(*app.Progression, bool)) {
	value := scanned
	if initial != nil {
		value = *initial
	}
	checked := ui.NewSignal(initial != nil)
	level := ui.NewSignal(strconv.Itoa(value.Level))
	breakthrough := ui.NewSignal(strconv.Itoa(value.Breakthrough))
	validLevel := ui.NewMemo(func() bool { _, ok := progressionInteger(level.Get(), 1); return ok })
	validTier := ui.NewMemo(func() bool { _, ok := progressionInteger(breakthrough.Get(), 0); return ok })
	commit := func() {
		if !checked.Peek() {
			change(nil, true)
			return
		}
		levelValue, levelOK := progressionInteger(level.Peek(), 1)
		tierValue, tierOK := progressionInteger(breakthrough.Peek(), 0)
		if !levelOK || !tierOK {
			change(nil, false)
			return
		}
		change(&app.Progression{Level: levelValue, Breakthrough: tierValue}, true)
	}
	ui.Watch(checked.Get, func(enabled, _ bool) {
		if enabled {
			level.Set(strconv.Itoa(scanned.Level))
			breakthrough.Set(strconv.Itoa(scanned.Breakthrough))
		}
		commit()
	})
	ui.Watch(level.Get, func(_, _ string) { commit() })
	ui.Watch(breakthrough.Get, func(_, _ string) { commit() })
	ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(7), s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(label).Style(s.FontWeight(s.Bold))
		ui.Checkbox(checked, t["simulate_progression"]).Label(label + " · " + t["simulate_progression"]).Disabled(busy)
		ui.Show(checked, func() {
			ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(t["level"])
					ui.TextInput(level).Label(label + " · " + t["level"]).Disabled(busy).Style(s.Width(150)).Invalid(func() bool { return !validLevel.Get() })
				})
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(t["progression_ascension"])
					ui.TextInput(breakthrough).Label(label + " · " + t["progression_ascension"]).Disabled(busy).Style(s.Width(150)).Invalid(func() bool { return !validTier.Get() })
				})
			})
		})
	})
}

func progressionInteger(input string, minimum int) (int, bool) {
	value, err := strconv.Atoi(strings.TrimSpace(input))
	// Keep progression values exactly representable in both desktop clients.
	const maxExactInteger = 1<<53 - 1
	return value, err == nil && value >= minimum && int64(value) <= maxExactInteger
}

func arcConditionInputs(options []app.ArcConditionOption, characters []app.WorkspaceCharacter, selected map[app.ArcConditionKey]int, t map[string]string, busy *ui.Signal[bool], change func(app.ArcConditionKey, int)) {
	if len(options) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(7), s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(t["arc_conditions_title"]).Style(s.FontWeight(s.Bold))
		ui.Text(t["arc_conditions_note"]).Style(s.TextColor(s.Palette.TextMuted))
		for _, option := range options {
			label := strings.Trim(strings.Join([]string{option.ArcName, t["team_trigger_"+option.Trigger]}, " · "), " ·")
			if i := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == option.CharacterID }); i >= 0 {
				label = characters[i].Name + " · " + label
			}
			if option.MaxStacks > 1 {
				names := []string{t["arc_condition_inactive"]}
				for stack := 1; stack <= option.MaxStacks; stack++ {
					names = append(names, strings.ReplaceAll(t["arc_condition_stacks"], "{count}", strconv.Itoa(stack)))
				}
				choice := ui.NewSignal(names[min(max(0, selected[option.ArcConditionKey]), len(names)-1)])
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(label)
					ui.Select(choice, names).Label(label).Disabled(busy)
				})
				watchStrategyInput(choice, func(next string) { change(option.ArcConditionKey, max(0, slices.Index(names, next))) })
			} else {
				choice := ui.NewSignal(selected[option.ArcConditionKey] > 0)
				ui.Checkbox(choice, label).Disabled(busy)
				watchStrategyInput(choice, func(on bool) {
					stacks := 0
					if on {
						stacks = 1
					}
					change(option.ArcConditionKey, stacks)
				})
			}
		}
	})
}
