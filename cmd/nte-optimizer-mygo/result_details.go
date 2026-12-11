package main

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"
	"golang.org/x/text/number"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/scoring"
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

func (p prototype) resultBuffs(result app.OptimizationResult, printer *message.Printer) {
	t := p.catalog.UI
	if result.AllyBuffs == nil && len(result.TeamAllies) > 0 {
		ui.Text(t["build_buffs_old_result"])
	}
	if result.AllyBuffs != nil {
		buffTable(t["ally_buffs_title"], func() {
			if len(result.AllyBuffs) == 0 {
				ui.Text(t["ally_buffs_none"])
			}
			for _, buff := range result.AllyBuffs {
				value := t["ally_buff_value_unavailable"]
				if buff.Value != nil {
					value = allyBuffAmount(printer, *buff.Value, buff.Percent)
				}
				stat := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p.catalog.Stats[buff.PropertyID]), "%"))
				value += " " + firstLabel(stat, t["other_bonus_fallback"])
				if buff.PerStack {
					value += " · " + t["ally_buff_per_stack"]
				}
				state := t["ally_buff_not_included"]
				if buff.Included {
					state = t["ally_buff_included"]
				}
				buffTableRow(func() {
					p.characterPill(buff.CharacterID, buff.CharacterName)
					description := []string{buff.AbilityName, buff.Condition}
					if buff.Duration != nil {
						description = append(description, strings.ReplaceAll(t["buff_duration_seconds"], "{seconds}", printer.Sprintf("%.0f", *buff.Duration)))
					}
					description = slices.DeleteFunc(description, func(part string) bool { return strings.TrimSpace(part) == "" })
					if len(description) > 0 {
						ui.Text(strings.Join(description, " · ")).Style(s.TextColor(s.Palette.TextMuted))
					}
				}, func() {
					ui.Text(value).Style(s.FontWeight(s.Bold), s.TextColor(s.Hex("#a7f3d0")))
					if buff.Included {
						comparisonBadge(state, true)
					} else {
						ui.Text(state).Style(s.Padding(2, 6), s.Radius(5), s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.TextMuted))
					}
				})
			}
		})
	}
	type personalBuff struct{ source, equipment, values string }
	var personal []personalBuff
	for _, source := range slices.Sorted(maps.Keys(result.Stats.Sources)) {
		if source == optimizer.ArcScenarioSource || !strings.HasSuffix(source, "_conditional") {
			continue
		}
		stats := result.Stats.Sources[source]
		var values []string
		for _, property := range slices.Sorted(maps.Keys(stats)) {
			value := stats[property]
			if value == 0 {
				continue
			}
			label := firstLabel(p.catalog.Stats[property], property)
			percent := displayPercent(property) || strings.HasSuffix(strings.TrimSpace(label), "%")
			values = append(values, allyBuffAmount(printer, value, percent)+" "+strings.TrimSpace(strings.TrimSuffix(label, "%")))
		}
		if len(values) == 0 {
			continue
		}
		row := personalBuff{source: firstLabel(p.catalog.StatSources[source], t["other_bonus_fallback"]), values: strings.Join(values, " · ")}
		switch {
		case source == "weapon_conditional" && result.Weapon != nil:
			row.equipment = result.Weapon.Name
		case source == "set_conditional":
			row.equipment = result.Set.Name
		}
		personal = append(personal, row)
	}
	var included, informational []app.TeamPreviewEffect
	for _, effect := range result.BuffEffects {
		if effect.Kind == "skill" && slices.ContainsFunc(result.AllyBuffs, func(buff app.AllyBuffSummary) bool {
			return effect.ID == buff.LegacyEffectID && (effect.CharacterID == buff.CharacterID || slices.Contains(effect.SourceIDs, buff.CharacterID))
		}) {
			continue
		}
		if effect.Included {
			included = append(included, effect)
		} else {
			informational = append(informational, effect)
		}
	}
	if len(personal)+len(included) > 0 || !slices.ContainsFunc(result.AllyBuffs, func(buff app.AllyBuffSummary) bool { return buff.Included }) {
		buffTable(t["build_buffs_included"], func() {
			if len(personal)+len(included) == 0 {
				ui.Text(t["build_buffs_none"])
			}
			for _, row := range personal {
				buffTableRow(func() {
					ui.Text(row.source).Style(s.FontWeight(s.Bold))
					if row.equipment != "" {
						ui.Text(row.equipment).Style(s.TextColor(s.Palette.TextMuted))
					}
				}, func() {
					ui.Text(row.values).Style(s.TextColor(s.Hex("#a7f3d0")))
				})
			}
			for _, effect := range included {
				p.buffEffect(effect, printer)
			}
		})
	}
	if len(informational) > 0 {
		buffTable(t["build_buffs_informational"], func() {
			for _, effect := range informational {
				p.buffEffect(effect, printer)
			}
		})
	}
}

func buffTable(label string, rows func()) {
	ui.Column().Role(ui.RoleTable).Label(label).Style(s.Width(s.Fill), s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Role(ui.RoleRow).Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(s.Hex("#171b24"))).Children(func() {
			ui.Text(label).Role(ui.RoleColumnHeader).Style(s.FontWeight(s.Bold))
		})
		rows()
	})
}

func buffTableRow(source, effect func()) {
	ui.Row().Role(ui.RoleRow).Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start), s.Wrap(true), s.Padding(10, 12), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Column().Role(ui.RoleCell).Style(s.Width(0), s.MinWidth(190), s.Grow(1), s.Gap(5)).Children(source)
		ui.Column().Role(ui.RoleCell).Style(s.Width(0), s.MinWidth(210), s.Grow(1), s.Gap(5)).Children(effect)
	})
}

func allyBuffAmount(printer *message.Printer, value float64, percent bool) string {
	sign := "+"
	if value < 0 {
		sign = "−"
	}
	if percent {
		return sign + printer.Sprint(number.Percent(math.Abs(value), number.MaxFractionDigits(2)))
	}
	return sign + printer.Sprint(number.Decimal(math.Abs(value), number.MaxFractionDigits(1)))
}

func (p prototype) effectName(effect app.TeamPreviewEffect) string {
	return firstLabel(effect.EquipmentName, p.catalog.Abilities[effect.ID], p.catalog.UI["team_source_"+effect.Kind])
}

func (p prototype) buffEffect(effect app.TeamPreviewEffect, printer *message.Printer) {
	t := p.catalog.UI
	buffTableRow(func() {
		if effect.CharacterID != 0 && len(effect.SourceNames) == 1 {
			p.characterPill(effect.CharacterID, effect.SourceNames[0])
		}
		ui.Text(strings.Join(append(slices.Clone(effect.SourceNames), p.effectName(effect)), " · ")).Style(s.FontWeight(s.Bold))
		if trigger := t["team_trigger_"+effect.Trigger]; trigger != "" {
			ui.Text(trigger).Style(s.TextColor(s.Palette.TextMuted))
		}
	}, func() {
		stats := effect.ProjectedStats
		if effect.Bonus != nil {
			stats = []nte.Stat{*effect.Bonus}
		}
		values := []string{}
		for _, stat := range stats {
			values = append(values, signedResultStat(printer, stat.Value, stat.Percent)+" "+firstLabel(p.catalog.Stats[stat.PropertyID], stat.PropertyID))
		}
		if effect.Duration > 0 {
			values = append(values, strings.ReplaceAll(t["buff_duration_seconds"], "{seconds}", strconv.Itoa(effect.Duration)))
		}
		if len(values) > 0 {
			ui.Text(strings.Join(values, " · "))
		}
		description := t["team_effect_"+effect.Detail]
		if effect.Kind == "set" {
			description = p.catalog.SetEffects[effect.ID+"_"+strconv.Itoa(effect.Pieces)]
		}
		if description != "" && (effect.Kind != "skill" || len(stats) == 0) {
			key := effect.ID + "_" + strconv.Itoa(effect.Star)
			p.gameEffectText(description, p.catalog.ForkEffectParameters[key], printer)
		}
		if effect.NonStacking {
			ui.Text(t["team_effect_non_stacking"])
		}
		if len(effect.DamageTags)+len(effect.AnyDamageTags) > 0 {
			ui.Text(t["arc_condition_matching_damage"])
		}
	})
}

type burstStep struct {
	character    int
	name, action string
	duration     int
	effects      []app.TeamPreviewEffect
}

func planBurst(effects []app.TeamPreviewEffect) []burstStep {
	ordered := slices.Clone(effects)
	slices.SortStableFunc(ordered, func(a, b app.TeamPreviewEffect) int {
		return cmp.Compare(max(1, len(a.SourceIDs)), max(1, len(b.SourceIDs)))
	})
	var steps []burstStep
	for _, effect := range ordered {
		if !effect.Included {
			continue
		}
		action := firstLabel(effect.RotationAction, effect.Trigger)
		if action != "ultimate" && action != "skill" && action != "redirect_press" {
			continue
		}
		sources := effect.SourceIDs
		if len(sources) == 0 {
			sources = []int{effect.CharacterID}
		}
		index := slices.IndexFunc(steps, func(step burstStep) bool { return step.action == action && slices.Contains(sources, step.character) })
		if index < 0 {
			name := ""
			if len(effect.SourceNames) > 0 {
				name = effect.SourceNames[0]
			}
			steps = append(steps, burstStep{character: sources[0], name: name, action: action})
			index = len(steps) - 1
		}
		step := &steps[index]
		step.effects = append(step.effects, effect)
		if effect.Duration > 0 && (step.duration == 0 || effect.Duration < step.duration) {
			step.duration = effect.Duration
		}
	}
	slices.SortStableFunc(steps, func(a, b burstStep) int { return cmp.Compare(b.duration, a.duration) })
	return steps
}

func (p prototype) resultRotation(result app.OptimizationResult, characters []app.WorkspaceCharacter) {
	t := p.catalog.UI
	if p.suggestedRotation(result, characters) {
		return
	}
	steps := planBurst(result.BuffEffects)
	if len(steps) == 0 {
		if result.BuffEffects == nil && len(result.TeamAllies) > 0 {
			ui.Text(t["build_buffs_old_result"])
		} else {
			ui.Text(t["rotation_no_setup"])
		}
		return
	}
	ui.Text(t["rotation_burst_title"]).Role(ui.RoleHeading).Level(3).Style(s.FontWeight(s.Bold))
	ui.Text(t["rotation_burst_assumptions"])
	ui.Column().Role(ui.RoleList).Label(t["rotation_burst_title"]).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i, step := range steps {
			name := step.name
			if index := slices.IndexFunc(characters, func(c app.WorkspaceCharacter) bool { return c.CharacterID == step.character }); index >= 0 {
				name = characters[index].Name
			}
			p.rotationRow(i+1, step.character, name, false, func() {
				ui.Text(name + " · " + t["rotation_action_"+step.action]).Style(s.FontWeight(s.Bold))
				for _, effect := range step.effects {
					label := p.effectName(effect)
					if effect.Duration > 0 {
						label += " · " + strings.ReplaceAll(t["buff_duration_seconds"], "{seconds}", strconv.Itoa(effect.Duration))
					}
					if effect.Trigger != step.action {
						label += " · " + t["team_trigger_"+effect.Trigger]
					}
					ui.Text(label)
				}
			})
		}
		name := t["team_active_badge"]
		id := 0
		if result.Character != nil {
			name, id = result.Character.Name, result.Character.CharacterID
		}
		p.rotationRow(len(steps)+1, id, name, true, func() {
			ui.Text(name + " · " + t["rotation_action_ultimate"]).Style(s.FontWeight(s.Bold))
			ui.Text(t["rotation_burst_finish"])
		})
	})
}

func (p prototype) sourceStats(values map[string]float64, printer *message.Printer) string {
	out := []string{}
	for _, id := range slices.Sorted(maps.Keys(values)) {
		label := firstLabel(p.catalog.Stats[id], id)
		out = append(out, label+" "+statDisplay(printer, nte.Stat{Value: values[id], Percent: displayPercent(id) || strings.HasSuffix(strings.TrimSpace(label), "%")}))
	}
	if len(out) == 0 {
		return "—"
	}
	return strings.Join(out, " · ")
}

func (p prototype) scoreDetails(result app.OptimizationResult, rank int, printer *message.Printer) {
	t := p.catalog.UI
	title := strings.ReplaceAll(t["why_build_score"], "{number}", printer.Sprintf("%02d", rank))
	ui.Text(title).Role(ui.RoleHeading).Level(2).Style(s.FontSize(20), s.FontWeight(s.Bold))
	ranking := result.Solution.Ranking
	if ranking == nil {
		ui.Text(t["score_ranking"] + " · " + printer.Sprintf("%.6f", buildScore(result)))
		return
	}
	ui.Text(t["objective_fit_section"]).Style(s.FontWeight(s.Bold))
	ui.Text(t["objective_fit_detail"])
	display := func(id string, value float64) string {
		return statDisplay(printer, nte.Stat{Value: value, Percent: displayPercent(id)})
	}
	columns := func(name, value, target, weight, points string, heading bool) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
			values := []string{name, value, target, weight, points}
			for i, value := range values {
				cell := ui.Text(value)
				if i == 0 {
					cell.Style(s.Width(0), s.Grow(2), s.MinWidth(0), s.FontWeight(s.Bold))
				} else {
					cell.Style(s.Width(0), s.Grow(1), s.MinWidth(0))
				}
				if heading {
					cell.Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			}
		})
	}
	if len(ranking.Contributions) > 0 {
		columns(t["contribution"], t["build_value"], t["target"], t["linked_weight"], t["points"], true)
	}
	for _, entry := range ranking.Contributions {
		label := firstLabel(p.catalog.Stats[entry.PropertyID], entry.PropertyID)
		if entry.Source != "" {
			key := "secondary_stats"
			if entry.Source == "main" {
				key = "primary_stats"
			}
			label += " · " + t[key]
			if entry.InputPropertyID != "" && entry.InputPropertyID != entry.PropertyID {
				label += " · " + firstLabel(p.catalog.Stats[entry.InputPropertyID], entry.InputPropertyID)
			}
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		columns(label, display(firstLabel(entry.InputPropertyID, entry.PropertyID), entry.Value), display(entry.PropertyID, entry.Target), printer.Sprintf("%.2f", entry.Importance), printer.Sprintf("%.4f", entry.Points), false)
		if entry.Target > 0 && entry.Source == "" {
			ui.Text(strings.ReplaceAll(t["target_progress"], "{percent}", printer.Sprintf("%.2f", entry.Value/entry.Target*100))).Style(s.TextColor(s.Palette.TextMuted))
			if entry.Points >= 0 {
				ui.Text(objectiveFormula(entry, printer)).Style(s.TextColor(s.Palette.TextMuted))
			}
		}
	}
	ui.Text(t["objective_fit_subtotal"] + " · " + printer.Sprintf("%.6f", ranking.Objectives))
	ui.Text(t["objective_fit_subtotal_detail"]).Style(s.TextColor(s.Palette.TextMuted))
	ui.Text(t["equipment_relevance_section"]).Style(s.FontWeight(s.Bold))
	ui.Text(t["equipment_relevance_detail"])
	scoreEntry := func(label string, score float64, contributions []scoring.Contribution) {
		ui.Text(label + " · " + printer.Sprintf("%.4f", score)).Style(s.FontWeight(s.Bold))
		if len(contributions) == 0 {
			ui.Text(t["no_weighted_contribution"]).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		for _, contribution := range contributions {
			key := "secondary_stats"
			if contribution.Source == "main" {
				key = "primary_stats"
			}
			text := firstLabel(p.catalog.Stats[contribution.PropertyID], contribution.PropertyID) + " (" + t[key] + "): " + display(contribution.PropertyID, contribution.EffectiveValue) + " ÷ " + display(contribution.PropertyID, contribution.ReferenceValue) + " × " + printer.Sprintf("%.2f", contribution.Weight) + " = " + printer.Sprintf("%.4f", contribution.Score)
			if contribution.Capped {
				text += " · " + t["capped_value"]
			}
			ui.Text(text).Style(s.TextColor(s.Palette.TextMuted))
		}
	}
	for i, entry := range result.Modules {
		scoreEntry(strings.ReplaceAll(t["module_label"], "{number}", strconv.Itoa(i+1)), entry.Breakdown.Total, entry.Breakdown.Contributions)
	}
	var cartridge []scoring.Contribution
	if result.CartridgeBreakdown != nil {
		cartridge = result.CartridgeBreakdown.Contributions
	}
	scoreEntry(t["score_cartridge"]+" · "+firstLabel(result.Set.Name, "—"), result.Solution.CartridgeScore, cartridge)
	ui.Text(t["score_set_bonus"] + " · " + printer.Sprintf("%.6f", result.Solution.SetBonusScore))
	ui.Text(strings.ReplaceAll(t["set_relevance_detail"], "{set}", firstLabel(result.Set.Name, "—"))).Style(s.TextColor(s.Palette.TextMuted))
	ui.Text(t["equipment_quality_detail"] + " · " + printer.Sprintf("%.6f", ranking.Equipment))
	ui.Text(t["equipment_relevance_subtotal_detail"]).Style(s.TextColor(s.Palette.TextMuted))
	ui.Text(t["equipment_tie_break"] + " · " + printer.Sprintf("%.6f", ranking.TieBreak))
	ui.Text(t["equipment_tie_break_detail"]).Style(s.TextColor(s.Palette.TextMuted))
	ui.Text(t["total_ranking"] + " · " + printer.Sprintf("%.6f", ranking.Score)).Style(s.FontWeight(s.Bold))
	ui.Text(t["total_ranking_detail"]).Style(s.TextColor(s.Palette.TextMuted))
}

// objectiveFormula describes the utility curves used by optimizer.objectiveUtility.
func objectiveFormula(entry optimizer.RankingContribution, printer *message.Printer) string {
	if entry.ScoreScale > 0 {
		capped := min(max(entry.Value, 0), entry.Target)
		return printer.Sprintf("10 × %.2f × %.2f ÷ (%.2f + %.2f)", entry.Importance, capped, entry.ScoreScale, capped)
	}
	ratio := max(entry.Value/entry.Target, 0)
	if ratio < 1 {
		return printer.Sprintf("(%.2f%%⁴) × %.2f × 10", ratio*100, entry.Importance)
	}
	return printer.Sprintf("[1 + min(%.2f%%, 25%%) × 0.2] × %.2f × 10", (ratio-1)*100, entry.Importance)
}

func (p prototype) advancedDetails(result app.OptimizationResult, printer *message.Printer) {
	t := p.catalog.UI
	ui.Text(t["understand_result"]).Style(s.FontSize(20), s.FontWeight(s.Bold))
	quality := "best_solution_found_detail"
	if result.Solution.Complete {
		switch result.OptimizationMode {
		case "exact-objective", "exact-score":
			quality = "best_solution_confirmed_detail"
		}
	}
	protection := strconv.Itoa(result.ExcludedEquipped)
	if result.IncludeEquipped {
		protection = t["protection_ignored_detail"]
	}
	ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.Wrap(true)).Children(func() {
		for _, item := range []struct{ key, value string }{
			{"weighted_module_score", printer.Sprintf("%.2f", result.Solution.ModuleScore)},
			{"weighted_cartridge_score", printer.Sprintf("%.2f", result.Solution.CartridgeScore)},
			{"set_bonus_score_detail", printer.Sprintf("%.2f", result.Solution.SetBonusScore)},
			{"combinations_detail", printer.Sprintf("%d", result.Solution.Visited)},
			{"solution_quality_detail", t[quality]},
			{"protected_pieces_detail", protection},
		} {
			ui.Column().Style(s.MinWidth(150), s.Padding(8), s.Gap(4), s.Radius(6), s.Background(s.Hex("#202632"))).Children(func() {
				ui.Text(t[item.key]).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(11))
				ui.Text(item.value).Style(s.FontWeight(s.Bold))
			})
		}
	})
	for _, warning := range result.TeamWarnings {
		ui.Text(t["team_warning_"+warning]).Style(s.TextColor(s.Hex("#fde68a")))
	}
	weaponDescription, weaponParameters := p.arcEffectText(result.Weapon)
	summarizeArc := false
	if weapon := result.Weapon; weapon != nil {
		key := weapon.ForkID + "_" + strconv.Itoa(weapon.Star)
		if catalogDescription := p.catalog.ForkEffects[key]; catalogDescription != "" {
			_, missing := formatGameEffect(catalogDescription, weaponParameters, printer)
			summarizeArc = !missing
		}
	}
	setDescriptions := []string{}
	summarizeSet := result.Solution.SetMatchedCount >= 2
	for _, count := range []int{2, 4} {
		if result.Solution.SetMatchedCount < count {
			continue
		}
		description := p.catalog.SetEffects[result.Set.ID+"_"+strconv.Itoa(count)]
		_, missing := formatGameEffect(description, nil, printer)
		if description == "" || missing {
			summarizeSet = false
		}
		if description != "" {
			setDescriptions = append(setDescriptions, description)
		}
	}
	for _, source := range slices.Sorted(maps.Keys(result.Stats.Sources)) {
		if summarizeArc && (source == "weapon_conditional" || source == "weapon_permanent") || summarizeSet && (source == "set" || source == "set_conditional") {
			continue
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(4), s.Radius(6), s.Background(s.Hex("#202632"))).Children(func() {
			ui.Text(firstLabel(p.catalog.StatSources[source], t["other_bonus_fallback"])).Style(s.FontWeight(s.Bold))
			if source == "console_trait" && result.Character != nil {
				p.gameEffectText(p.catalog.ConsoleTraitEffects[strconv.Itoa(result.Character.CharacterID)], nil, printer)
			}
			ui.Text(p.sourceStats(result.Stats.Sources[source], printer))
		})
	}
	if weaponDescription != "" {
		ui.Text(t["arc_effect"]).Style(s.FontWeight(s.Bold))
		p.gameEffectText(weaponDescription, weaponParameters, printer)
	}
	if len(setDescriptions) > 0 {
		ui.Text(firstLabel(result.Set.Name, t["set_bonus_score_detail"])).Style(s.FontWeight(s.Bold))
		for _, description := range setDescriptions {
			p.gameEffectText(description, nil, printer)
		}
	}
}
