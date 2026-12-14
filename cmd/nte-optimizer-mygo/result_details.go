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
		{Title: t["statistic"], MinWidth: 110, Frozen: true, RowHeader: true},
		{Title: t["in_game"], MinWidth: 126, Align: s.End},
		{Title: t["build"], MinWidth: 126, Align: s.End},
		{Title: t["stat_delta_game"], MinWidth: 68, Align: s.End},
		{Title: t["objective_label"], MinWidth: 82, Align: s.End},
		{Title: t["stat_delta_goal"], MinWidth: 104, Align: s.End},
	}
	showDelta := func(delta float64, percent bool, accessibilityKey string, reached bool) {
		zero := statDisplay(printer, nte.Stat{Percent: percent})
		equal := statDisplay(printer, nte.Stat{Value: math.Abs(delta), Percent: percent}) == zero
		full := signedResultStat(printer, delta, percent)
		shown := full
		if equal {
			shown = zero
		}
		if percent {
			shown = strings.TrimSuffix(shown, " %") + " " + t["points_short"]
		}
		color := s.Palette.TextMuted
		if accessibilityKey == "maximum_result" || delta < 0 && !equal {
			color = s.Hex("#fca5a5")
		} else if delta > 0 && !equal || reached {
			color = s.Hex("#6ee7b7")
		}
		if reached {
			shown += " ✓"
			full += " ✓"
		}
		label := strings.ReplaceAll(t[accessibilityKey], "{value}", full)
		ui.Text(shown).Label(label).Tooltip(label).Style(s.TextColor(color), s.FontWeight(s.Bold))
	}
	const rowHeight = 43
	buildTable(result.Goals, func(row target.GoalProgress) string { return row.PropertyID }, cols, float32(min(len(result.Goals), 8)*rowHeight+36), func(goal target.GoalProgress, col int) {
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
			if hasCurrent {
				showDelta(goal.Current-current.Current, goal.Percent, "in_game_result", false)
			} else {
				ui.Text("—").Label(t["in_game_unavailable"]).Tooltip(t["in_game_unavailable"]).Style(s.TextColor(s.Palette.TextMuted))
			}
		case 4:
			if goal.Maximum > 0 && goal.Current > goal.Maximum {
				ui.Text(statDisplay(printer, nte.Stat{Value: goal.Maximum, Percent: goal.Percent})).Tooltip(t["max_strict"])
				return
			}
			ui.Text(statDisplay(printer, nte.Stat{Value: goal.Minimum, Percent: goal.Percent}))
		case 5:
			delta, key := goal.Current-goal.Minimum, "objective_result"
			reached := goal.Reached
			if goal.Maximum > 0 && goal.Current > goal.Maximum {
				reached = false
				delta, key = goal.Current-goal.Maximum, "maximum_result"
			}
			showDelta(delta, goal.Percent, key, reached)
		}
	}, nil).RowHeight(rowHeight).Label(t["tab_stats"])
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
	details := ui.NewSignal[*app.DamageGroup](nil)
	columns := []ui.TableColumn{
		{Title: t["action"], MinWidth: 140, Frozen: true, RowHeader: true},
		{Title: t["current_average"], MinWidth: 112, Align: s.End},
		{Title: t["build_average"], MinWidth: 112, Align: s.End},
		{Title: t["average_gain"], MinWidth: 90, Align: s.End},
	}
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
	damageValues := func(group app.DamageGroup) (current, build, currentCritical, critical float64, buffed [4]*float64) {
		periodic := group.Category == "dot" || group.Category == "reaction"
		build, current, critical, currentCritical = group.BuildDamage, group.CurrentDamage, group.BuildCrit, group.CurrentCrit
		if periodic {
			build, current, critical, currentCritical = group.BuildMaxTick, group.CurrentMaxTick, group.BuildMaxCritTick, group.CurrentMaxCritTick
		}
		if value := group.Buffed; value != nil {
			buffed = [4]*float64{&value.Current, &value.CurrentCrit, &value.Build, &value.BuildCrit}
		}
		return
	}
	buildTable(damage.Groups, func(group app.DamageGroup) string { return group.ID }, columns, float32(min(len(damage.Groups), 6)*62+36), func(group app.DamageGroup, col int) {
		current, build, _, _, buffed := damageValues(group)
		switch col {
		case 0:
			label := strings.ReplaceAll(t["damage_action_details"], "{action}", group.Name)
			ui.Button("").Label(label).Tooltip(label).Style(s.Width(s.Fill), s.Padding(4, 0), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Align(s.Start)).
				OnClick(func() { details.Set(&group) }).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					titleColor := s.Palette.Text
					switch group.Category {
					case "reaction":
						titleColor = s.Hex("#fed7aa")
					case "dot":
						titleColor = s.Hex("#f0abfc")
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Text(group.Name).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold), s.TextColor(titleColor), s.SingleLine(true))
						ui.Text("›").Style(s.TextColor(s.Palette.TextMuted))
					})
					category := firstLabel(group.ActionType, group.Category)
					ui.Text(t[damageActionLabel(category)]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		case 1:
			showDamage(current, buffed[0], false, false)
		case 2:
			showDamage(build, buffed[2], true, false)
		case 3:
			if current > 0 {
				gain := build/current - 1
				color := s.Palette.TextMuted
				if math.Round(gain*10000) < 0 {
					color = s.Hex("#fca5a5")
				} else if math.Round(gain*10000) > 0 {
					color = s.Hex("#6ee7b7")
				}
				ui.Text(rankingDamageGain(printer, gain)).Style(s.TextColor(color), s.FontWeight(s.Bold))
			} else {
				ui.Text("—")
			}
		}
	}, nil).RowHeight(62).Label(t["tab_damage"])
	notes := sectionDisclosure(ui.NewSignal(false), t["damage_calculation_notes"], nil)
	notes.Panel(func(panel ui.Element) {
		panel.Style(s.Gap(6)).Children(func() {
			ui.Text(t["damage_buffed_legend"])
			if slices.ContainsFunc(damage.Groups, func(row app.DamageGroup) bool { return row.ID == "scorch" }) {
				ui.Text(t["scorch_note"])
			}
			ui.Text(t["enemy_note"])
		})
	})
	ui.DialogFor(details, func(group *app.DamageGroup, panel ui.Element) {
		label := strings.ReplaceAll(t["damage_action_details"], "{action}", group.Name)
		panel.Label(label).Style(s.Width(460), s.Padding(18), s.Gap(9)).Children(func() {
			ui.Text(label).Style(s.FontSize(18), s.FontWeight(s.Bold))
			if group.Description != "" {
				ui.Text(group.Description)
			}
			if group.Category == "dot" || group.Category == "reaction" {
				stacks := max(1, group.MaxStacks)
				key := "stack_one"
				if stacks > 1 {
					key = "stack_many"
				}
				ui.Text(t["tick"] + " · " + printer.Sprintf("%d", stacks) + " " + t[key])
				if group.ID == "scorch" {
					ui.Text(t["crit_fixed"] + " · " + t["without_atk"])
				}
			} else {
				key := "component_one"
				if group.Instances > 1 {
					key = "component_many"
				}
				ui.Text(t["full_action"] + " · " + printer.Sprintf("%d", group.Instances) + " " + t[key])
			}
			_, _, currentCritical, critical, buffed := damageValues(*group)
			ui.Text(t["damage_critical_details"]).Style(s.FontWeight(s.Bold))
			ui.Row().Style(s.Gap(22)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(t["current_crit"])
					showDamage(currentCritical, buffed[1], false, true)
				})
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(t["build_crit"])
					showDamage(critical, buffed[3], true, true)
				})
			})
			ui.Text(t["damage_buffed_legend"]).Style(s.TextColor(s.Palette.TextMuted))
			ui.Button(t["mygo_close"]).OnClick(func() { details.Set(nil) })
		})
	})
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
