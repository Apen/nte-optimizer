package main

import (
	"cmp"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/desktopreport"
	"nte-optimizer/internal/nte"
)

type outcome struct {
	result  app.OptimizationResult
	elapsed time.Duration
}

type rankedBuild struct {
	rank    int
	result  app.OptimizationResult
	gain    float64
	hasGain bool
}

type moduleRule uint8

const (
	modulePinned moduleRule = iota + 1
	moduleExcluded
)

type buildResultActions struct {
	report            *desktopreport.Log
	refreshCharacters func() ([]app.WorkspaceCharacter, error)
	profileName       string
	rankingStats      []string
	characters        []app.WorkspaceCharacter
	rules             *ui.Signal[map[string]moduleRule]
	toggle            func(string, moduleRule)
	save              func(app.OptimizationResult) error
}

func rankBuilds(result app.OptimizationResult) []rankedBuild {
	builds := make([]rankedBuild, 0, len(result.Alternatives)+1)
	seen := map[string]bool{}
	add := func(build app.OptimizationResult) {
		id := buildSignature(build)
		if seen[id] {
			return
		}
		seen[id] = true
		gain, ok := averageDamageGain(build.Damage)
		builds = append(builds, rankedBuild{result: build, gain: gain, hasGain: ok})
	}
	add(result)
	for _, item := range result.Alternatives {
		build := result
		build.Solution = item.Solution
		build.Modules = item.Modules
		build.Weapon = item.Weapon
		build.WeaponConditionalNote = item.WeaponConditionalNote
		if result.Cartridge == nil || item.Cartridge == nil || result.Cartridge.EquippedCharacterID != item.Cartridge.EquippedCharacterID {
			build.CartridgeEquippedCharacterName = ""
		}
		build.Cartridge = item.Cartridge
		build.CartridgeBreakdown = item.CartridgeBreakdown
		build.Stats = item.Stats
		build.Set = item.Set
		build.Goals = item.Goals
		build.ConditionalGoals = item.ConditionalGoals
		build.AllyBuffs = item.AllyBuffs
		build.BuffEffects = item.BuffEffects
		build.Damage = item.Damage
		add(build)
	}
	slices.SortStableFunc(builds, func(a, b rankedBuild) int { return cmp.Compare(buildScore(b.result), buildScore(a.result)) })
	for i := range builds {
		builds[i].rank = i + 1
	}
	return builds
}

func buildScore(result app.OptimizationResult) float64 {
	if result.Solution.Ranking != nil {
		return result.Solution.Ranking.Score
	}
	return result.Solution.Score
}

func buildSignature(result app.OptimizationResult) string {
	modules := make([]string, 0, len(result.Modules))
	for _, entry := range result.Modules {
		modules = append(modules, strconv.Quote(entry.Module.LocalID))
	}
	slices.Sort(modules)
	cartridge := result.Solution.SelectedCartridgeID
	if cartridge == "" && result.Cartridge != nil {
		cartridge = result.Cartridge.LocalID
	}
	return fmt.Sprintf("%q%q%q%s", result.Solution.SelectedWeaponID, cartridge, firstLabel(result.Solution.SelectedSetID, result.Set.ID), strings.Join(modules, ","))
}

func averageDamageGain(analysis *app.DamageAnalysis) (float64, bool) {
	if analysis == nil {
		return 0, false
	}
	occurrences := map[string]int{}
	for _, action := range analysis.Groups {
		if condition := action.ActionCondition; condition != nil {
			occurrences[condition.ExclusiveGroup]++
		}
	}
	total, count := 0., 0
	for _, action := range analysis.Groups {
		if condition := action.ActionCondition; condition != nil && occurrences[condition.ExclusiveGroup] > 1 {
			continue
		}
		current, build := action.CurrentDamage, action.BuildDamage
		if action.Category == "dot" || action.Category == "reaction" {
			if action.CurrentMaxTick != 0 {
				current = action.CurrentMaxTick
			}
			if action.BuildMaxTick != 0 {
				build = action.BuildMaxTick
			}
		}
		if current <= 0 || math.IsNaN(current) || math.IsInf(current, 0) || math.IsNaN(build) || math.IsInf(build, 0) {
			continue
		}
		total += build/current - 1
		count++
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}

func (p prototype) results(value outcome, printer *message.Printer, actions buildResultActions) {
	t := p.catalog.UI
	builds := rankBuilds(value.result)
	defaultRank := 1
	if value.elapsed == 0 {
		signature := buildSignature(value.result)
		if i := slices.IndexFunc(builds, func(row rankedBuild) bool { return buildSignature(row.result) == signature }); i >= 0 {
			defaultRank = i + 1
		}
	}
	selected := ui.NewSignal(defaultRank)
	roster := ui.NewSignalFunc(actions.characters, nil)
	tab := ui.NewSignal(0)
	saveStatus := ui.NewSignal("")
	detail := ui.NewSignal(0)
	if len(builds) > 1 {
		comparison := sectionDisclosure(ui.NewSignal(false), t["compare_builds"], func() string {
			return printer.Sprintf("%d", min(100, len(builds)))
		})
		comparison.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				p.rankingTable(builds[:min(100, len(builds))], actions.rankingStats, selected, printer)
			})
		})
	}
	ui.Dynamic(func() {
		index := selected.Get() - 1
		if index < 0 || index >= len(builds) {
			return
		}
		row := builds[index]
		result := row.result
		name := t["build"]
		if result.Character != nil {
			name = result.Character.Name
		}
		save := func() {
			key := "save_local_build_success"
			if err := actions.save(result); err != nil {
				log.Print(err)
				key = "save_local_build_error"
			} else if actions.refreshCharacters != nil {
				if updated, err := actions.refreshCharacters(); err == nil {
					roster.Set(updated)
				} else {
					log.Print(err)
				}
			}
			saveStatus.Set(strings.ReplaceAll(t[key], "{number}", strconv.Itoa(index+1)))
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true), s.Padding(14), s.Radius(10), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(225), s.Gap(10), s.Align(s.Center)).Children(func() {
					if result.Character != nil {
						p.gameImage(assetFile("characters", strconv.Itoa(result.Character.CharacterID)), name, 48, 48, false)
					}
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(strings.ReplaceAll(t["selected_build_rank"], "{number}", printer.Sprintf("%02d", index+1))).
							Role(ui.RoleHeading).Level(2).Style(s.FontSize(17), s.FontWeight(s.Bold))
						profile := firstLabel(actions.profileName, name)
						ui.Text(profile).Tooltip(profile).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
						ui.Text(characterBuildProgression(result, t)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})
				ui.Row().Style(s.Gap(15), s.Align(s.Center)).Children(func() {
					scoreLabel := t["why_score"]
					score := printer.Sprintf("%.2f", buildScore(result))
					ui.Button("").Label(scoreLabel).Description(t["objective_score"]+" · "+score).Tooltip(scoreLabel).OnClick(func() { detail.Set(1) }).
						Style(s.Padding(5, 8), s.Background(s.Transparent), s.BorderColor(s.Transparent)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Gap(4)).Children(func() {
								ui.Text(t["objective_score"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
								ui.Text("ⓘ").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							})
							ui.Text(score).Style(s.FontSize(24), s.FontWeight(s.Bold))
						})
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(t["average_damage_gain"]).Tooltip(t["average_damage_gain_detail"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						gain, color := "—", s.Palette.TextMuted
						if row.hasGain {
							gain = rankingDamageGain(printer, row.gain)
							if math.Round(row.gain*10000) > 0 {
								color = s.Hex("#6ee7b7")
							} else if math.Round(row.gain*10000) < 0 {
								color = s.Hex("#fca5a5")
							}
						}
						ui.Text(gain).Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(color))
					})
				})
				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if !confirmedOptimal(result) {
						ui.Text(t["search_approximate_short"]).Tooltip(t["optimality_unconfirmed"]).
							Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Hex("#fde68a")))
					}
					label := strings.ReplaceAll(t["save_local_build"], "{number}", strconv.Itoa(index+1))
					ui.PrimaryButton(label).Tooltip(t["save_local_build_description"]).Style(s.Width(200), s.Height(38)).
						Disabled(result.Character == nil || actions.save == nil).OnClick(save)
				})
			})
			ui.Show(func() bool { return saveStatus.Get() != "" }, func() {
				ui.Text(saveStatus).Role(ui.RoleStatus)
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				tabs := ui.Tabs(tab, t["tab_stats"], t["tab_damage"], t["tab_buffs"], t["tab_rotation"], t["tab_equipment"])
				tabs.Label(t["build_details"])
				equipmentCount := len(result.Modules)
				if result.Cartridge != nil {
					equipmentCount++
				}
				if result.Weapon != nil {
					equipmentCount++
				}
				countLabel := printer.Sprintf("%d", equipmentCount)
				tabs.Choice(4).Description(countLabel).Style(s.Gap(6)).Children(func() {
					ui.Text(countLabel).Style(s.Padding(2, 5), s.Radius(4), s.Background(s.Palette.SurfacePressed), s.FontSize(11))
				})
				ui.Dynamic(func() {
					switch tab.Get() {
					case 0:
						p.resultStats(result, printer)
					case 1:
						p.resultDamage(result.Damage, printer)
					case 2:
						p.resultBuffs(result, printer)
					case 3:
						p.resultRotation(result, roster.Get())
					case 4:
						current := actions
						current.characters = roster.Get()
						p.resultEquipment(result, current, printer)
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Button(t["understand_result"]).OnClick(func() { detail.Set(2) })
					if actions.report != nil && len(actions.report.Entries) > 0 {
						optimizationLogButton(*actions.report, t, p.lang)
					}
					if value.elapsed > 0 {
						label := strings.NewReplacer("{total}", printer.Sprintf("%.1f", float64(value.elapsed)/float64(time.Millisecond)),
							"{search}", printer.Sprintf("%d", value.result.PhaseMS["search"])).Replace(t["mygo_timing"])
						ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
			open := ui.NewSignal(false)
			ui.Watch(detail.Get, func(value, _ int) { open.Set(value > 0) })
			ui.Watch(open.Get, func(value, _ bool) {
				if !value {
					detail.Set(0)
				}
			})
			ui.Dialog(open, func(panel ui.Element) {
				panel.Label(func() string {
					if detail.Get() == 1 {
						return strings.ReplaceAll(t["why_build_score"], "{number}", printer.Sprintf("%02d", index+1))
					}
					return t["understand_result"]
				}).Style(s.Width(700), s.MaxHeight(570), s.Padding(20), s.Gap(9))
				panel.Children(func() {
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Dynamic(func() {
								switch detail.Get() {
								case 1:
									p.scoreDetails(result, index+1, printer)
								case 2:
									p.advancedDetails(result, printer)
								}
							})
						})
					})
					ui.Button(t["mygo_close"]).OnClick(func() { detail.Set(0) })
				})
			})
		})
	})
	ui.Watch(selected.Get, func(_, _ int) { saveStatus.Set(""); detail.Set(0) })
}

func (p prototype) rankingTable(builds []rankedBuild, ids []string, selected *ui.Signal[int], printer *message.Printer) {
	t := p.catalog.UI
	columns := []ui.TableColumn{
		{ID: "rank", Title: t["build"], Width: 65, Frozen: true, Fixed: true, Sortable: true},
		{ID: "score", Title: t["ranking"], MinWidth: 131, Align: s.End, Sortable: true},
		{ID: "BasicDamageIndex", Title: t["basic_damage"], MinWidth: 91, Align: s.End, Sortable: true},
		{ID: "gain", Title: t["average_damage_gain"], MinWidth: 113, Align: s.End, Sortable: true},
	}
	seen := map[string]bool{"BasicDamageIndex": true, "AverageDamageGain": true}
	percent := map[string]bool{}
	for _, goal := range builds[0].result.Goals {
		percent[goal.PropertyID] = goal.Percent
	}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		columns = append(columns, ui.TableColumn{ID: id, Title: firstLabel(p.catalog.Stats[id], id), MinWidth: 74, Align: s.End, Sortable: true})
	}
	columns = append(columns, ui.TableColumn{ID: "set", Title: t["set"], MinWidth: 144, Sortable: true})
	order := ui.NewSignal(ui.SortOrder{Column: "score", Descending: true})
	ui.Watch(order.Get, func(current, previous ui.SortOrder) {
		if current.Column != previous.Column && current.Column != "rank" && current.Column != "set" && !current.Descending {
			current.Descending = true
			order.Set(current)
		}
	})
	setOrder := collate.New(language.Make(p.lang))
	data := ui.NewMemoFunc(func() []rankedBuild {
		sort := order.Get()
		rows := slices.Clone(builds)
		slices.SortStableFunc(rows, func(a, b rankedBuild) int {
			var diff int
			switch sort.Column {
			case "rank":
				diff = cmp.Compare(a.rank, b.rank)
			case "score":
				diff = cmp.Compare(rankingTableScore(a.result), rankingTableScore(b.result))
			case "gain":
				if a.hasGain != b.hasGain {
					if a.hasGain {
						return -1
					}
					return 1
				}
				diff = cmp.Compare(a.gain, b.gain)
			case "set":
				diff = setOrder.CompareString(a.result.Set.Name, b.result.Set.Name)
			default:
				diff = cmp.Compare(a.result.Stats.Derived[sort.Column], b.result.Stats.Derived[sort.Column])
			}
			if diff == 0 {
				return cmp.Compare(a.rank, b.rank)
			}
			if sort.Descending {
				return -diff
			}
			return diff
		})
		return rows
	}, func(a, b []rankedBuild) bool {
		return slices.EqualFunc(a, b, func(a, b rankedBuild) bool { return a.rank == b.rank })
	})
	ui.Text(t["ranking_damage_context"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	buildTable(data, func(row rankedBuild) int { return row.rank }, columns, float32(min(len(builds), 10)*37+36), func(row rankedBuild, col int) {
		id := columns[col].ID
		if id == "rank" {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.Text(printer.Sprintf("#%02d", row.rank)).Style(s.FontWeight(s.Bold))
				ui.Show(func() bool { return selected.Get() == row.rank }, func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent))
				})
			})
			return
		}
		var label string
		switch id {
		case "score":
			label = "—"
			if detail := row.result.Solution.Ranking; detail != nil {
				label = printer.Sprintf("%.2f", detail.Score)
			}
		case "set":
			label = firstLabel(row.result.Set.Name, "—")
		case "gain":
			label = "—"
			if row.hasGain {
				label = rankingDamageGain(printer, row.gain)
			}
		default:
			label = statDisplay(printer, nte.Stat{Value: row.result.Stats.Derived[id], Percent: displayPercent(id) || percent[id] || strings.HasSuffix(strings.TrimSpace(p.catalog.Stats[id]), "%")})
		}
		cell := ui.Text(label)
		if id == "score" {
			cell.Style(s.FontWeight(s.Bold))
		} else if id == "set" {
			cell.Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(label)
		}
	}, map[string]string{"gain": t["average_damage_gain_detail"]}).Sort(order).Select(selected).RowHeight(37).Label(t["build_comparison"]).
		RowLabel(func(row rankedBuild) string {
			return strings.ReplaceAll(t["build_number"], "{number}", strconv.Itoa(row.rank))
		})
}

func rankingTableScore(result app.OptimizationResult) float64 {
	if detail := result.Solution.Ranking; detail != nil {
		return detail.Score
	}
	return math.Inf(-1)
}

func rankingDamageGain(printer *message.Printer, gain float64) string {
	prefix := ""
	if math.Round(gain*10000) > 0 {
		prefix = "+"
	}
	if math.Round(gain*10000) == 0 {
		gain = 0
	}
	return prefix + printer.Sprint(number.Percent(gain, number.MaxFractionDigits(2)))
}
