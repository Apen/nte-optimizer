package main

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/target"
)

func (p prototype) resultStats(result app.OptimizationResult, printer *message.Printer) {
	t := p.catalog.UI
	baseline := goalsByProperty(result.CurrentGoals)
	buffed := goalsByProperty(result.ConditionalGoals)
	scannedBuffed := goalsByProperty(result.CurrentConditionalGoals)
	withBuffs := func(goal target.GoalProgress, stats *optimizer.StatSummary, fallback map[string]target.GoalProgress, proposed bool) {
		display := func(value float64) string { return statDisplay(printer, nte.Stat{Value: value, Percent: goal.Percent}) }
		shown := display(goal.Current)
		var values map[string]float64
		if stats != nil {
			values = stats.DerivedWithAllBuffs
			if values == nil {
				values = stats.DerivedConditional
			}
		}
		value, ok := values[goal.PropertyID]
		if !ok {
			var legacy target.GoalProgress
			legacy, ok = fallback[goal.PropertyID]
			value = legacy.Current
		}
		if ok && display(value) != shown {
			arrow, color := "↑", s.Hex("#a7f3d0")
			if value < goal.Current {
				arrow, color = "↓", s.Hex("#fecaca")
			}
			buff := display(value)
			ui.Text(shown+" ("+arrow+" "+buff+")").
				Label(shown+" · "+t["with_all_buffs"]+" "+buff).
				Tooltip(t["with_all_buffs_help"]).Style(s.FontWeight(s.Bold), s.TextColor(color))
			return
		}
		cell := ui.Text(shown)
		if proposed {
			cell.Style(s.FontWeight(s.Bold))
		}
	}
	if len(result.Goals) == 0 {
		ui.Text(t["no_stats"])
		return
	}
	cols := []ui.TableColumn{
		{Title: strings.ToUpper(t["statistic"]), MinWidth: 150},
		{Title: strings.ToUpper(t["in_game"]), MinWidth: 130, Align: s.End},
		{Title: strings.ToUpper(t["with_build"]), MinWidth: 130, Align: s.End},
		{Title: strings.ToUpper(t["objective_label"]), MinWidth: 105, Align: s.End},
		{Title: strings.ToUpper(t["result"]), MinWidth: 170, Align: s.End},
	}
	buildTable(result.Goals, func(row target.GoalProgress) string { return row.PropertyID }, cols, float32(min(len(result.Goals), 8)*56+36), func(goal target.GoalProgress, col int) {
		current, hasCurrent := baseline[goal.PropertyID]
		switch col {
		case 0:
			ui.Text(firstLabel(p.catalog.Stats[goal.PropertyID], goal.Label, goal.PropertyID)).Style(s.FontWeight(s.Bold))
		case 1:
			if !hasCurrent {
				ui.Text("—")
			} else {
				withBuffs(current, result.CurrentStats, scannedBuffed, false)
			}
		case 2:
			withBuffs(goal, &result.Stats, buffed, true)
		case 3:
			ui.Text(statDisplay(printer, nte.Stat{Value: goal.Minimum, Percent: goal.Percent}))
		case 4:
			delta, key := goal.Current-goal.Minimum, "objective_result"
			reached := goal.Reached
			if goal.Maximum > 0 && goal.Current > goal.Maximum {
				reached = false
				delta, key = goal.Current-goal.Maximum, "maximum_result"
			}
			value := signedResultStat(printer, delta, goal.Percent)
			if reached {
				value += " ✓"
			}
			ui.Column().Style(s.Gap(3), s.Align(s.End)).Children(func() {
				if hasCurrent {
					gameDelta := goal.Current - current.Current
					comparisonBadge(strings.ReplaceAll(t["in_game_result"], "{value}", signedResultStat(printer, gameDelta, goal.Percent)), gameDelta >= 0)
				} else {
					ui.Text(t["in_game_unavailable"]).Style(s.Padding(2, 6), s.Radius(5), s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.TextMuted))
				}
				comparisonBadge(strings.ReplaceAll(t[key], "{value}", value), reached)
			})
		}
	}, nil).RowHeight(56).Label(t["tab_stats"])
}

func comparisonBadge(label string, positive bool) {
	background, foreground := s.Hex("#42232b"), s.Hex("#fecaca")
	if positive {
		background, foreground = s.Hex("#17352f"), s.Hex("#a7f3d0")
	}
	ui.Text(label).Style(s.Padding(3, 7), s.Radius(12), s.Background(background), s.TextColor(foreground), s.FontSize(11), s.FontWeight(s.Bold))
}

func goalsByProperty(goals []target.GoalProgress) map[string]target.GoalProgress {
	byProperty := make(map[string]target.GoalProgress, len(goals))
	for _, goal := range goals {
		byProperty[goal.PropertyID] = goal
	}
	return byProperty
}

func signedResultStat(printer *message.Printer, value float64, percent bool) string {
	sign := "±"
	if value > 0 {
		sign = "+"
	} else if value < 0 {
		sign = "−"
	}
	return sign + statDisplay(printer, nte.Stat{Value: math.Abs(value), Percent: percent})
}

func (p prototype) resultDamage(damage *app.DamageAnalysis, printer *message.Printer) {
	t := p.catalog.UI
	if damage == nil || damage.Status == "unavailable" {
		ui.Text(t["damage_unavailable"])
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		ui.Text(strings.ReplaceAll(t["boss_badge"], "{level}", printer.Sprintf("%d", damage.Enemy.Level))).
			Style(s.Padding(4, 9), s.Radius(12), s.Background(s.Hex("#3b2044")), s.TextColor(s.Hex("#f0abfc")), s.FontSize(11), s.FontWeight(s.Bold))
	})
	columns := []ui.TableColumn{{Title: t["action"], Width: 245, Frozen: true, RowHeader: true}, {Title: t["measure"], Width: 140}, {Title: t["current_average"], Width: 127, Align: s.End}, {Title: t["current_crit"], Width: 115, Align: s.End}, {Title: t["build_average"], Width: 127, Align: s.End}, {Title: t["build_crit"], Width: 115, Align: s.End}, {Title: t["average_gain"], Width: 116, Align: s.End}}
	showDamage := func(value float64, boost *float64, required, critical bool) {
		if !required && value == 0 {
			ui.Text("—")
			return
		}
		label := printer.Sprintf("%.0f", math.Round(value))
		var cell ui.Element
		if boost != nil && math.Round(*boost) != math.Round(value) {
			arrow := "↑"
			if *boost < value {
				arrow = "↓"
			}
			buffed := printer.Sprintf("%.0f", math.Round(*boost))
			cell = ui.Text(label + " (" + arrow + " " + buffed + ")").
				Label(label + " · " + t["with_all_buffs"] + " " + buffed).
				Tooltip(t["with_all_buffs_help"])
		} else {
			cell = ui.Text(label)
		}
		if critical {
			cell.Style(s.TextColor(s.Hex("#fde68a")), s.FontWeight(s.Bold))
		}
	}
	buildTable(damage.Groups, func(group app.DamageGroup) string { return group.ID }, columns, float32(min(len(damage.Groups), 6)*68+36), func(group app.DamageGroup, col int) {
		periodic := group.Category == "dot" || group.Category == "reaction"
		build, current, critical, currentCritical := group.BuildDamage, group.CurrentDamage, group.BuildCrit, group.CurrentCrit
		if periodic {
			build, current, critical, currentCritical = group.BuildMaxTick, group.CurrentMaxTick, group.BuildMaxCritTick, group.CurrentMaxCritTick
		}
		var buffed [4]*float64
		if value := group.Buffed; value != nil {
			buffed = [4]*float64{&value.Current, &value.CurrentCrit, &value.Build, &value.BuildCrit}
		}
		switch col {
		case 0:
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				titleColor := s.Palette.Text
				switch group.Category {
				case "reaction":
					titleColor = s.Hex("#fed7aa")
				case "dot":
					titleColor = s.Hex("#f0abfc")
				}
				ui.Text(group.Name).Tooltip(group.Description).Style(s.FontWeight(s.Bold), s.TextColor(titleColor))
				category := firstLabel(group.ActionType, group.Category)
				ui.Text(t[damageActionLabel(category)]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				if group.Description != "" {
					ui.Text(group.Description).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
		case 1:
			ui.Column().Style(s.Gap(3)).Children(func() {
				if periodic {
					stacks := max(1, group.MaxStacks)
					key := "stack_one"
					if stacks > 1 {
						key = "stack_many"
					}
					ui.Text(t["tick"] + " · " + printer.Sprintf("%d", stacks) + " " + t[key])
					if group.ID == "scorch" {
						ui.Text(t["crit_fixed"]+" · "+t["without_atk"]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
					return
				}
				ui.Text(t["full_action"])
				key := "component_one"
				if group.Instances > 1 {
					key = "component_many"
				}
				ui.Text(printer.Sprintf("%d", group.Instances)+" "+t[key]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		case 2:
			showDamage(current, buffed[0], false, false)
		case 3:
			showDamage(currentCritical, buffed[1], false, true)
		case 4:
			showDamage(build, buffed[2], true, false)
		case 5:
			showDamage(critical, buffed[3], true, true)
		case 6:
			if current > 0 {
				color := s.Hex("#6ee7b7")
				if build < current {
					color = s.Hex("#fca5a5")
				}
				ui.Text(printer.Sprintf("%+.1f %%", 100*(build/current-1))).Style(s.TextColor(color), s.FontWeight(s.Bold))
			} else {
				ui.Text("—")
			}
		}
	}, nil).RowHeight(68).Label(t["tab_damage"])
	if slices.ContainsFunc(damage.Groups, func(row app.DamageGroup) bool { return row.ID == "scorch" }) {
		ui.Text(t["scorch_note"]).Style(s.TextColor(s.Palette.TextMuted))
	}
	ui.Text(t["enemy_note"]).Style(s.TextColor(s.Palette.TextMuted))
}

func damageActionLabel(actionType string) string {
	switch actionType {
	case "ultimate":
		return "skill_ultimate"
	case "skill":
		return "skill_ability"
	case "basic_attack":
		return "skill_basic_attack"
	case "qte":
		return "skill_qte"
	case "charged_attack", "dodge_counter", "plunging_attack", "dot", "reaction":
		return "damage_type_" + actionType
	default:
		return "damage_type_other"
	}
}
