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
)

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
