package main

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/target"
)

type strategyDraft struct {
	settings    app.WeightOverrides
	goals       []string
	available   map[string]target.Goal
	mainOptions []string
}

func makeStrategyDraft(profile app.ProfileSummary, targetData target.BuildTarget, saved *app.WeightOverrides, gear app.EquipmentCatalog, catalog locale.PresentationCatalog) strategyDraft {
	draft := strategyDraft{
		settings:  app.WeightOverrides{MainStats: slices.Clone(profile.MainStats), Weights: maps.Clone(profile.Weights), Goals: make(map[string]app.SavedGoalSettings), TeamAllies: []app.TeamAlly{}},
		available: map[string]target.Goal{},
	}
	if saved != nil {
		draft.settings.MainStats = slices.Clone(saved.MainStats)
		draft.settings.Weights = maps.Clone(saved.Weights)
		draft.settings.ArcForkID = saved.ArcForkID
		if saved.TeamAllies != nil {
			draft.settings.TeamAllies = slices.Clone(saved.TeamAllies)
		}
	}
	if draft.settings.Weights == nil {
		draft.settings.Weights = map[string]float64{}
	}
	for legacy, property := range map[string]string{"AtkBase": "AtkUp", "HPMaxBase": "HPMaxUp", "HPUp": "HPMaxUp", "DefBase": "DefUp"} {
		if value, ok := draft.settings.Weights[legacy]; ok {
			draft.settings.Weights[property] = max(draft.settings.Weights[property], value)
			delete(draft.settings.Weights, legacy)
		}
	}
	units := map[string]bool{}
	addUnits := func(stats []nte.Stat) {
		for _, stat := range stats {
			if _, exists := units[stat.PropertyID]; !exists {
				units[stat.PropertyID] = stat.Percent
			}
		}
	}
	for _, item := range gear.Modules {
		addUnits(item.MainStats)
		addUnits(item.SubStats)
	}
	for _, item := range gear.Cartridges {
		addUnits(item.MainStats)
		addUnits(item.SubStats)
		for _, stat := range item.MainStats {
			if !slices.Contains(draft.mainOptions, stat.PropertyID) {
				draft.mainOptions = append(draft.mainOptions, stat.PropertyID)
			}
		}
	}
	for _, id := range draft.settings.MainStats {
		if !slices.Contains(draft.mainOptions, id) {
			draft.mainOptions = append(draft.mainOptions, id)
		}
	}
	for id, label := range catalog.Stats {
		switch id {
		case "AtkBase", "AtkUp", "AtkAdd", "DefBase", "DefUp", "DefAdd", "HPMaxBase", "HPMaxUp", "HPMaxAdd", "HPUp":
			continue
		}
		percent, known := units[id]
		if !known {
			percent = strings.HasSuffix(strings.TrimSpace(label), "%")
		}
		draft.available[id] = target.Goal{PropertyID: id, Label: label, Percent: percent}
	}
	for _, goal := range targetData.Goals {
		id := goal.PropertyID
		draft.available[id] = goal
		draft.goals = append(draft.goals, id)
		initial := app.SavedGoalSettings{Target: goal.Minimum, Tolerance: .05}
		if saved != nil {
			if value, ok := saved.Goals[id]; ok {
				initial = value
			} else if goal.Maximum > 0 {
				ceiling := goal.Maximum
				initial.Maximum = ceiling
			}
		} else if goal.Maximum > 0 {
			ceiling := goal.Maximum
			initial.Maximum = ceiling
		}
		draft.settings.Goals[id] = initial
	}
	if saved != nil {
		var custom []string
		for id, settings := range saved.Goals {
			if !settings.Custom || slices.Contains(draft.goals, id) {
				continue
			}
			custom = append(custom, id)
			draft.available[id] = target.Goal{PropertyID: id, Label: settings.Label, Percent: settings.Percent}
			draft.settings.Goals[id] = settings
		}
		slices.Sort(custom)
		draft.goals = append(draft.goals, custom...)
	}
	return draft
}

func (d *strategyDraft) weightProperty(id string) string {
	var family []string
	switch id {
	case "AtkFinal":
		family = []string{"AtkUp", "AtkAdd"}
	case "HPFinal":
		family = []string{"HPMaxUp", "HPMaxAdd"}
	case "DefFinal":
		family = []string{"DefUp", "DefAdd"}
	default:
		return id
	}
	if d.settings.Weights[family[1]] > d.settings.Weights[family[0]] {
		return family[1]
	}
	return family[0]
}

func (d *strategyDraft) request() (app.WeightOverrides, map[string]app.GoalTuning) {
	settings := d.settings
	settings.MainStats = slices.Clone(settings.MainStats)
	settings.Weights = maps.Clone(settings.Weights)
	settings.Goals = maps.Clone(settings.Goals)
	settings.TeamAllies = slices.Clone(settings.TeamAllies)
	tunings := make(map[string]app.GoalTuning, len(settings.Goals))
	for id, goal := range settings.Goals {
		if goal.Disabled {
			continue
		}
		tuning := app.GoalTuning{Target: goal.Target, Tolerance: goal.Tolerance, Importance: max(0, settings.Weights[d.weightProperty(id)]), StrictMinimum: goal.StrictMinimum, Custom: goal.Custom, Label: goal.Label, Percent: goal.Percent}
		if goal.Minimum != nil {
			tuning.Minimum = *goal.Minimum
		} else if goal.StrictMinimum {
			tuning.Minimum = goal.Target * (1 - goal.Tolerance)
		}
		if goal.Maximum != 0 {
			tuning.Maximum = goal.Maximum
		}
		tunings[id] = tuning
	}
	return settings, tunings
}

type selectOption struct{ id, label string }

func orderedOptions(ids []string, label func(string) string) []selectOption {
	options := make([]selectOption, len(ids))
	for i, id := range ids {
		options[i] = selectOption{id, label(id)}
	}
	slices.SortStableFunc(options, func(a, b selectOption) int {
		if compare := strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label)); compare != 0 {
			return compare
		}
		return strings.Compare(a.id, b.id)
	})
	return options
}

func watchStrategyInput[T comparable](input *ui.Signal[T], change func(T)) {
	last := input.Peek()
	ui.Watch(input.Get, func(value, _ T) {
		if value != last {
			last = value
			change(value)
		}
	})
}

func strategyEditor(d *strategyDraft, catalog locale.PresentationCatalog, busy, exclude *ui.Signal[bool], changed, reset func()) {
	t := catalog.UI
	advanced := ui.NewSignal(false)
	revision := ui.NewSignal(0)
	notify := changed
	changed = func() {
		revision.Update(func(value int) int { return value + 1 })
		notify()
	}
	refresh := ui.NewSignal(0)
	label := func(id string) string { return firstLabel(catalog.Stats[id], d.available[id].Label, id) }
	mainOptions := orderedOptions(d.mainOptions, label)
	previousMain := slices.Clone(d.settings.MainStats)
	main := ui.NewSignalFunc(previousMain, slices.Equal[[]string])
	ui.WatchFunc(main.Get, func(ids, _ []string) {
		if !slices.Equal(ids, previousMain) {
			previousMain = slices.Clone(ids)
			d.settings.MainStats = previousMain
			changed()
		}
	}, slices.Equal[[]string])
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Radius(8), s.Background(s.Hex("#202632"))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(t["stats_section"]).Style(s.FontWeight(s.Bold))
			ui.Button(t["reset"]).Disabled(busy).OnClick(reset)
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(strings.ToUpper(t["stats_main"])).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(180)).Children(func() {
				removableOptions(main, mainOptions, busy, t["add_main_stat"], t["remove_filter"], func() string { return t["add_option"] })
			})
		})
		ui.Show(func() bool { return len(main.Get()) == 0 }, func() {
			ui.Text(t["profile_main_stat_required"]).Role(ui.RoleAlert).Style(s.TextColor(s.Hex("#fca5a5")))
		})
		ui.Dynamic(func() {
			refresh.Get()
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(t["statistic"]).Style(s.Width(0), s.Grow(1.2), s.MinWidth(130))
				ui.Text(t["weight"]).Style(s.Width(150)).Tooltip(t["weight_help"])
				ui.Text(t["objective_label"]).Style(s.Width(0), s.Grow(1), s.MinWidth(200))
			})
			visible := 0
			for _, id := range d.goals {
				goal := d.settings.Goals[id]
				if goal.Disabled {
					continue
				}
				visible++
				definition := d.available[id]
				scale, step := 1., 1.
				unit := t["points_short"]
				if definition.Percent {
					scale, step = 100, .1
					unit = "%"
				}
				title := label(id)
				property := d.weightProperty(id)
				goalValue := ui.NewSignal(goal.Target * scale)
				weight := ui.NewSignal(max(0, d.settings.Weights[property]))
				watchStrategyInput(goalValue, func(value float64) {
					item := d.settings.Goals[id]
					item.Target = value / scale
					d.settings.Goals[id] = item
					changed()
				})
				watchStrategyInput(weight, func(value float64) { d.settings.Weights[property] = value; changed() })
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8, 0), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					reference := strconv.FormatFloat(definition.Minimum*scale, 'f', -1, 64)
					if catalog.Locale == "fr" {
						reference = strings.ReplaceAll(reference, ".", ",")
					}
					if definition.Percent {
						reference += " %"
					}
					ui.Row().Style(s.Width(0), s.Grow(1.2), s.MinWidth(130), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(title).Style(s.Grow(1), s.MinWidth(0)).Tooltip(strings.ReplaceAll(t["reference"], "{value}", reference))
						remove := strings.ReplaceAll(t["remove_goal"], "{name}", title)
						ui.Button("×").Label(remove).Tooltip(remove).Disabled(busy).OnClick(func() {
							item := d.settings.Goals[id]
							item.Disabled = true
							d.settings.Goals[id] = item
							refresh.Update(func(v int) int { return v + 1 })
							changed()
						})
					})
					ui.Column().Style(s.Width(150), s.Gap(2)).Children(func() {
						strategyNumberInput(weight, numericField{limit: 10, step: .05, label: strings.ReplaceAll(t["weight_for"], "{name}", title)}, catalog, busy).Style(s.Width(s.Fill))
						ui.Show(func() bool { return weight.Get() == 0 }, func() {
							ui.Text(t["zero_weight_goal_hint"]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					})
					strategyNumberInput(goalValue, numericField{limit: math.MaxFloat64, step: step, label: t["objective_label"] + " " + title, unit: unit}, catalog, busy).Style(s.Width(0), s.Grow(1), s.MinWidth(200))

				})
			}
			if visible == 0 {
				ui.Text(t["no_stats"]).Style(s.TextColor(s.Palette.TextMuted))
			}
			available := []string{}
			for id := range d.available {
				if item, ok := d.settings.Goals[id]; !ok || item.Disabled {
					available = append(available, id)
				}
			}
			options := orderedOptions(available, label)
			picked := ui.NewSignal("")
			addLabel := t["add_objective_stat"]
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(strings.ToUpper(t["stats_objectives"])).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				optionSelect(ui.SelectBase(picked), func() []selectOption { return options }, addLabel, func() string { return addLabel }, func(string) bool { return false }).
					Style(s.Width(190)).Disabled(func() bool { return busy.Get() || len(options) == 0 })
			})
			watchStrategyInput(picked, func(id string) {
				if id == "" {
					return
				}
				item, exists := d.settings.Goals[id]
				if !exists {
					definition := d.available[id]
					item = app.SavedGoalSettings{Target: definition.Minimum, Tolerance: .05, Custom: true, Label: label(id), Percent: definition.Percent}
					d.goals = append(d.goals, id)
					if _, ok := d.settings.Weights[d.weightProperty(id)]; !ok {
						d.settings.Weights[d.weightProperty(id)] = 1
					}
				}
				item.Disabled = false
				d.settings.Goals[id] = item
				refresh.Update(func(v int) int { return v + 1 })
				changed()
			})
		})
		disclosure := ui.CollapsibleBase(advanced)
		disclosure.Trigger.Label(t["advanced_constraints"]).Style(s.Width(s.Fill), s.Gap(8), s.Padding(10), s.Align(s.Center), s.Wrap(true), s.Radius(8), s.Background(s.Palette.Surface), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(t["advanced_constraints"]).Style(s.Grow(1), s.FontWeight(s.Bold))
			ui.Text(func() string {
				revision.Get()
				count := 0
				if exclude.Get() {
					count++
				}
				for _, goal := range d.settings.Goals {
					if goal.Disabled {
						continue
					}
					if goal.StrictMinimum {
						count++
					}
					if goal.Maximum > 0 {
						count++
					}
				}
				if count == 0 {
					return t["strict_limits_description"]
				}
				return strings.ReplaceAll(t["active_constraints_count"], "{count}", strconv.Itoa(count))
			}).Style(s.TextColor(s.Palette.TextMuted))
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Gap(8)).Children(func() {
				ui.Checkbox(exclude, t["exclude_equipped"]).Disabled(busy)
				ui.Text(t["exclude_equipped_description"]).Style(s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(t["statistic"]).Style(s.Width(0), s.Grow(1.2), s.MinWidth(130))
					ui.Text(t["min_strict"]).Style(s.Width(150))
					ui.Text(t["max_strict"]).Style(s.Width(150))
				})
				ui.Dynamic(func() {
					refresh.Get()
					for _, id := range d.goals {
						goal := d.settings.Goals[id]
						if goal.Disabled {
							continue
						}
						scale, step := 1., 1.
						unit := t["points_short"]
						if d.available[id].Percent {
							scale, step = 100, .1
							unit = "%"
						}
						minValue, maxValue := 0., 0.
						if goal.Minimum != nil {
							minValue = *goal.Minimum
						} else if goal.StrictMinimum {
							minValue = goal.Target * (1 - goal.Tolerance)
						}
						if goal.Maximum != 0 {
							maxValue = goal.Maximum
						}
						minSignal, maxSignal := ui.NewSignal(minValue*scale), ui.NewSignal(maxValue*scale)
						title := label(id)
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8, 0), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
							ui.Text(title).Style(s.Grow(1))
							strategyNumberInput(minSignal, numericField{limit: math.MaxFloat64, step: step, label: t["min_strict"] + " " + title, unit: unit, placeholder: "—"}, catalog, busy).Style(s.Width(150))
							strategyNumberInput(maxSignal, numericField{limit: math.MaxFloat64, step: step, label: t["max_strict"] + " " + title, unit: unit, placeholder: "—"}, catalog, busy).Style(s.Width(150))
						})
						watchStrategyInput(minSignal, func(value float64) {
							item := d.settings.Goals[id]
							item.StrictMinimum = value > 0
							floor := value / scale
							item.Minimum = &floor
							d.settings.Goals[id] = item
							changed()
						})
						watchStrategyInput(maxSignal, func(value float64) {
							item := d.settings.Goals[id]
							ceiling := value / scale
							item.Maximum = ceiling
							d.settings.Goals[id] = item
							changed()
						})
					}
				})
			})
		})
	})
}

type numericField struct {
	limit, step              float64
	label, unit, placeholder string
}

func strategyNumberInput(value *ui.Signal[float64], field numericField, catalog locale.PresentationCatalog, busy *ui.Signal[bool]) ui.Element {
	limit, step, label := field.limit, field.step, field.label
	_, fraction, _ := strings.Cut(strconv.FormatFloat(step, 'f', -1, 64), ".")
	digits := len(fraction)
	format := func(value float64) string {
		if field.unit != "" && value == 0 {
			return ""
		}
		text := strconv.FormatFloat(value, 'f', digits, 64)
		if catalog.Locale == "fr" {
			return strings.ReplaceAll(text, ".", ",")
		}
		return text
	}
	text := ui.NewSignal(format(value.Peek()))
	watchStrategyInput(text, func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			value.Set(0)
			return
		}
		if catalog.Locale == "fr" {
			raw = strings.ReplaceAll(raw, ",", ".")
		}
		parsed, err := strconv.ParseFloat(raw, 64)
		if err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			bounded := min(limit, max(0, parsed))
			rounded, err := strconv.ParseFloat(strconv.FormatFloat(bounded, 'f', digits, 64), 64)
			if err == nil {
				value.Set(rounded)
			}
		}
	})
	changeBy := func(amount float64) {
		if !busy.Peek() {
			text.Set(format(min(limit, max(0, value.Peek()+amount))))
		}
	}
	return ui.Row().Style(s.Gap(4), s.Align(s.Center)).OnKey(func(event ui.KeyEvent) bool {
		if event.Mods != 0 {
			return false
		}
		switch event.Key {
		case ui.KeyUp:
			changeBy(step)
		case ui.KeyDown:
			changeBy(-step)
		default:
			return false
		}
		return true
	}).Children(func() {
		ui.TextInput(text).Placeholder(field.placeholder).Label(label).Disabled(busy).Style(s.Grow(1), s.MinWidth(0)).OnFocus(func(focused bool) {
			if !focused {
				text.Set(format(value.Peek()))
			}
		})
		if field.unit != "" {
			ui.Text(field.unit).Style(s.FontSize(11), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		}
		ui.Button("−").Style(s.Padding(5, 8)).Label(strings.ReplaceAll(catalog.UI["decrease_value"], "{label}", label)).
			Disabled(func() bool { return busy.Get() || value.Get() <= 0 }).OnClick(func() { changeBy(-step) })
		ui.Button("+").Style(s.Padding(5, 8)).Label(strings.ReplaceAll(catalog.UI["increase_value"], "{label}", label)).
			Disabled(func() bool { return busy.Get() || value.Get() >= limit }).OnClick(func() { changeBy(step) })
	})
}

func optionSelect(parts *ui.SelectParts[string], options func() []selectOption, label string, caption func() string, chosen func(string) bool) ui.Element {
	trigger := parts.Trigger.Label(label).Style(s.Width(s.Fill), s.Padding(7, 9), s.Gap(8), s.Align(s.Center), s.Radius(6), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Hex("#171b24"))).Children(func() {
		ui.Text(caption).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Text("▾").Style(s.TextColor(s.Palette.TextMuted))
	})
	parts.Popup(func(panel ui.Element) {
		panel.Style(s.MinWidth(150), s.Padding(5), s.Gap(3), s.Radius(7), s.Background(s.Palette.Surface), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		for _, option := range options() {
			parts.Item(option.id).Label(option.label).Style(s.Width(s.Fill), s.Padding(5), s.Gap(7), s.Radius(5), s.Hover(s.Background(s.Palette.SurfacePressed)), s.Focused(s.Background(s.Palette.SurfacePressed))).Children(func() {
				ui.Text(func() string {
					if chosen(option.id) {
						return "✓"
					}
					return ""
				}).Style(s.Width(12))
				ui.Text(option.label)
			})
		}
	})
	return trigger
}

func removableOptions(selected *ui.Signal[[]string], options []selectOption, busy *ui.Signal[bool], label, removeLabel string, caption func() string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
		removableOptionChips(selected, options, busy, removeLabel)
		ui.Box().Style(s.Width(0), s.Grow(1))
		removableOptionPicker(selected, options, busy, label, caption, s.Of(s.Width(158), s.NoShrink(true)))
	})
}

func removableOptionChips(selected *ui.Signal[[]string], options []selectOption, busy *ui.Signal[bool], removeLabel string) {
	names := make(map[string]string, len(options))
	for _, option := range options {
		names[option.id] = option.label
	}
	ui.For(selected.Get, func(id string) string { return id }, func(id string) {
		name := firstLabel(names[id], id)
		ui.Button(name+" ×").
			Label(removeLabel+" · "+name).
			Tooltip(removeLabel).
			Disabled(busy).
			Style(s.Padding(3, 6), s.Radius(12), s.FontSize(11)).
			OnClick(func() {
				selected.Set(slices.DeleteFunc(slices.Clone(selected.Peek()), func(value string) bool { return value == id }))
			})
	})
}

func removableOptionPicker(selected *ui.Signal[[]string], options []selectOption, busy *ui.Signal[bool], label string, caption func() string, size s.Attr) {
	choice := ui.NewSignal("")
	watchStrategyInput(choice, func(id string) {
		if id == "" {
			return
		}
		if !slices.Contains(selected.Peek(), id) {
			selected.Set(append(slices.Clone(selected.Peek()), id))
		}
		choice.Set("")
	})
	optionSelect(ui.SelectBase(choice), func() []selectOption {
		active := selected.Peek()
		return slices.DeleteFunc(slices.Clone(options), func(option selectOption) bool {
			return slices.Contains(active, option.id)
		})
	}, label, caption, func(string) bool { return false }).Style(size).Disabled(func() bool {
		return busy.Get() || len(selected.Get()) == len(options)
	})
}
