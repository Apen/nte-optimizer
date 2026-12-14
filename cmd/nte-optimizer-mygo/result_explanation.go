package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/scoring"
)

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

func confirmedOptimal(result app.OptimizationResult) bool {
	return result.Solution.Complete && (result.OptimizationMode == "exact-objective" || result.OptimizationMode == "exact-score")
}

func (p prototype) advancedDetails(result app.OptimizationResult, printer *message.Printer) {
	t := p.catalog.UI
	ui.Text(t["understand_result"]).Style(s.FontSize(20), s.FontWeight(s.Bold))
	quality := "best_solution_found_detail"
	if confirmedOptimal(result) {
		quality = "best_solution_confirmed_detail"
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
