package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

type gearReservations struct {
	modules, cartridges map[string]string
}

func savedGearReservations(characters []app.WorkspaceCharacter) gearReservations {
	reserved := gearReservations{modules: map[string]string{}, cartridges: map[string]string{}}
	ordered := slices.Clone(characters)
	slices.SortStableFunc(ordered, func(a, b app.WorkspaceCharacter) int { return cmp.Compare(a.Priority, b.Priority) })
	for _, character := range ordered {
		if character.Build == nil {
			continue
		}
		for _, id := range character.Build.ModuleIDs {
			if _, exists := reserved.modules[id]; id != "" && !exists {
				reserved.modules[id] = character.Name
			}
		}
		id := character.Build.CartridgeID
		if _, exists := reserved.cartridges[id]; id != "" && !exists {
			reserved.cartridges[id] = character.Name
		}
	}
	return reserved
}

func (p prototype) resultEquipment(result app.OptimizationResult, actions buildResultActions, printer *message.Printer) {
	t := p.catalog.UI
	reserved := savedGearReservations(actions.characters)
	viewport := ui.Current().Size()
	wide := ui.NewMemo(func() bool { return viewport.Get().Width >= 1280 })
	ui.Column().Style(s.Width(s.Fill), s.Padding(15), s.Gap(16), s.Radius(9), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Hex("#202632"))).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Dynamic(func() s.Attr {
			if wide.Get() {
				return s.Direction(s.Horizontal)
			}
			return s.Direction(s.Vertical)
		})).Children(func() {
			slot := func(content func()) {
				ui.Column().Style(s.Gap(10), s.Dynamic(func() s.Attr {
					if wide.Get() {
						return s.Of(s.Width(0), s.Grow(1))
					}
					return s.Width(s.Fill)
				})).Children(content)
			}
			if result.Character != nil {
				slot(func() { p.resultAccountGear(result, actions.characters, printer) })
			}
			slot(func() {
				ui.Text(t["console_grid"]).Style(s.FontSize(16), s.FontWeight(s.Bold))
				p.console(result.Grid, result.Solution, result.Modules, reserved.modules, printer)
			})
			if cartridge := result.Cartridge; cartridge != nil {
				slot(func() {
					ui.Text(t["selected_cartridge"]).Style(s.FontSize(16), s.FontWeight(s.Bold))
					p.resultCartridge(result, cartridge, actions.characters, reserved.cartridges[cartridge.LocalID], printer)
				})
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(t["modules_to_equip"]).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(t["modules_to_equip_description"]).Style(s.TextColor(s.Palette.TextMuted))
		})
		columns := ui.NewMemo(func() int { return equipmentColumns(viewport.Get().Width) })
		ui.Dynamic(func() {
			count := columns.Get()
			for start := 0; start < len(result.Modules); start += count {
				row := result.Modules[start:min(start+count, len(result.Modules))]
				cardGridRow(count, len(row), func(i int) {
					entry := row[i]
					p.resultModule(result, entry, start+i, actions, reserved.modules[entry.Module.LocalID], printer)
				})
			}
		})
	})
}
func resultGearCard(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(8), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(content)
}

func (p prototype) actorName(characters []app.WorkspaceCharacter, id int, fallback string) string {
	for _, item := range characters {
		if item.CharacterID == id {
			return item.Name
		}
	}
	return firstLabel(fallback, p.catalog.UI["owner_unknown"])
}

func (p prototype) gearOwner(characters []app.WorkspaceCharacter, id int, owner, reserved string) {
	t := p.catalog.UI
	if id == 0 && reserved == "" {
		ui.Text(t["available_state"]).Style(s.TextColor(s.Hex("#6ee7b7")))
	} else if id != 0 {
		p.characterPill(id, p.actorName(characters, id, owner))
	}
	if reserved != "" {
		p.reservationLabel(reserved)
	}
}

func (p prototype) reservationLabel(owner string) {
	ui.Text(strings.ReplaceAll(p.catalog.UI["reserved_by_character"], "{name}", owner)).Style(s.FontSize(11), s.TextColor(s.Hex("#fde68a")))
}

func (p prototype) resultAccountGear(result app.OptimizationResult, characters []app.WorkspaceCharacter, printer *message.Printer) {
	if result.Character == nil {
		return
	}
	t := p.catalog.UI
	char := result.Character
	label := func(key string, simulate bool) string {
		if simulate {
			return strings.ReplaceAll(t["simulated_progression_label"], "{label}", t[key])
		}
		return t[key]
	}
	ascension := func(level int) string {
		if level >= 6 {
			return t["ascension_max"]
		}
		return strings.ReplaceAll(t["ascension"], "{level}", strconv.Itoa(level))
	}
	resultGearCard(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			p.gameImage(assetFile("characters", strconv.Itoa(char.CharacterID)), char.Name, 58, 58, true)
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(label("account_build", result.Progression != nil && result.Progression.Character != nil)).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(char.Name).Style(s.FontWeight(s.Bold))
				ui.Text(t["level"] + " " + strconv.Itoa(char.Level) + " · " + ascension(char.BreakthroughLevel) + " · " + t["awakening_short"] + strconv.Itoa(char.AwakenLevel)).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	})
	arcLabel := label("arc_counted", result.Progression != nil && result.Progression.Arc != nil)
	weapon := result.Weapon
	if weapon == nil {
		resultGearCard(func() {
			ui.Text(arcLabel).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(t["unknown_arc"])
		})
		return
	}
	name := firstLabel(weapon.Name, weapon.ForkID)
	equipmentCard(name, func() {
		equipmentCardHeader("arcs", func() {
			p.gameImage(assetFile("forks", weapon.ForkID), name, 48, 48, true)
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(arcLabel).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(name).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(t["level"] + " " + strconv.Itoa(weapon.Level) + " · " + ascension(weapon.Breakthrough) + " · " + t["upgrade"] + " " + strconv.Itoa(weapon.Star)).Style(s.TextColor(s.Palette.TextMuted))
				if weapon.EquippedCharacterID != 0 {
					p.gearOwner(characters, weapon.EquippedCharacterID, "", "")
				}
			})
		})
		if effect, parameters := p.arcEffectText(weapon); effect != "" {
			arcCardEffect(t["arc_effect"], func() { p.gameEffectText(effect, parameters, printer) })
		}
	})
}

func (p prototype) arcEffectText(weapon *decoded.Weapon) (string, []decoded.ForkEffectParameter) {
	if weapon == nil {
		return "", nil
	}
	key := weapon.ForkID + "_" + strconv.Itoa(weapon.Star)
	text := p.catalog.ForkEffects[key]
	if text == "" && weapon.ActivePassive != nil {
		return weapon.ActivePassive.Description, nil
	}
	return text, p.catalog.ForkEffectParameters[key]
}

func (p prototype) resultCartridge(result app.OptimizationResult, cartridge *nte.Cartridge, characters []app.WorkspaceCharacter, reserved string, printer *message.Printer) {
	t := p.catalog.UI
	title := firstLabel(result.Set.Name, cartridge.SetName, cartridge.SetID)
	equipmentCard(title, func() {
		equipmentCardHeader("cartridges", func() {
			p.gameImage(assetFile("equipment/core", cartridge.GameItemID), title, 48, 48, true)
			ui.Column().Style(s.Gap(4), s.Width(0), s.Grow(1)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold))
				p.gearOwner(characters, cartridge.EquippedCharacterID, result.CartridgeEquippedCharacterName, reserved)
			})
			ui.Column().Style(s.Gap(5), s.Align(s.End), s.NoShrink(true)).Children(func() {
				equipmentRelevance(t, printer.Sprintf("%.2f", result.Solution.CartridgeScore))
				if result.Solution.SelectedSetID != "" {
					comparisonBadge(t["set_active"], true)
				}
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			if cartridge.SimulatedMainStatLevel != 0 {
				ui.Text(strings.NewReplacer("{current}", strconv.Itoa(cartridge.Level), "{target}", strconv.Itoa(cartridge.SimulatedMainStatLevel)).Replace(t["cartridge_upgrade_required"]))
				ui.Text(strings.ReplaceAll(t["cartridge_simulation_detail"], "{target}", strconv.Itoa(cartridge.SimulatedMainStatLevel))).Style(s.TextColor(s.Palette.TextMuted))
			}
			equipmentStatGroup(p.catalog, printer, cartridge.MainStats, t["main_attribute"], false)
			equipmentStatGroup(p.catalog, printer, cartridge.SubStats, t["secondary_attributes"], false)
			for _, description := range setTierDescriptions(p.catalog, cartridge.SetID) {
				p.gameEffectText(description, nil, printer)
			}
		})
	})
}

func equipmentRelevance(labels map[string]string, value string) {
	ui.Column().Style(s.NoShrink(true), s.Gap(3), s.Align(s.Center), s.Padding(6), s.Radius(6), s.Background(s.Palette.Surface)).Children(func() {
		ui.Text(labels["stat_relevance"]).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Tooltip(labels["stat_relevance_description"])
		ui.Text(value).Style(s.FontWeight(s.Bold))
	})
}
func setTierDescriptions(catalog locale.PresentationCatalog, setID string) []string {
	var descriptions []string
	for _, count := range []string{"2", "4"} {
		if text := catalog.SetEffects[setID+"_"+count]; text != "" {
			descriptions = append(descriptions, text)
		}
	}
	return descriptions
}

func (p prototype) moduleHeader(item nte.Module, label string, enlarge bool) {
	title := label
	if geometry := firstLabel(p.catalog.Geometries[item.Geometry], item.Geometry); geometry != "" {
		title += " · " + geometry
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
		p.gameImage(assetFile("equipment/module", item.GameItemID), title, 42, 42, enlarge)
		ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
	})
}
func (p prototype) resultModule(result app.OptimizationResult, entry app.OptimizationModule, index int, actions buildResultActions, reserved string, printer *message.Printer) {
	t := p.catalog.UI
	number := strings.ReplaceAll(t["module_label"], "{number}", strconv.Itoa(index+1))
	item := entry.Module
	equipmentCard(number, func() {
		equipmentCardHeader("modules", func() {
			ui.Box().Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), s.Background(s.Hex("#ae430a"))).Children(func() {
				ui.Text(strconv.Itoa(index + 1)).Style(s.FontWeight(s.Bold))
			})
			p.gameImage(assetFile("equipment/module", item.GameItemID), number, 42, 42, true)
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(number).Style(s.FontWeight(s.Bold)).Tooltip(firstLabel(p.catalog.Geometries[item.Geometry], item.Geometry))
				p.gearOwner(actions.characters, item.EquippedCharacterID, entry.EquippedCharacterName, reserved)
			})
			ui.Column().Style(s.Gap(5), s.Align(s.End), s.NoShrink(true)).Children(func() {
				equipmentRelevance(t, printer.Sprintf("%.2f", entry.Breakdown.Total))
				if slices.Contains(result.Set.RequiredGeometries, item.Geometry) {
					comparisonBadge(t["piece_set"], true)
				}
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			p.resultModuleStats(item, printer)
			if actions.rules == nil || actions.toggle == nil {
				return
			}
			ui.Row().Style(s.Gap(7), s.Wrap(true)).Children(func() {
				for _, option := range []struct {
					rule             moduleRule
					key, selectedKey string
				}{{modulePinned, "lock", "locked_state"}, {moduleExcluded, "exclude", "excluded_state"}} {
					selected := func() bool { return actions.rules.Get()[item.LocalID] == option.rule }
					ui.Button(func() string {
						if selected() {
							return t[option.selectedKey]
						}
						return t[option.key]
					}).Label(t[option.key] + " · " + number).
						Checked(selected).OnClick(func() { actions.toggle(item.LocalID, option.rule) })
				}
			})
		})
	})
}

func (p prototype) resultModuleStats(item nte.Module, printer *message.Printer) {
	t := p.catalog.UI
	if item.SimulatedMainStatLevel > 0 {
		ui.Text(moduleUpgradeLabel(t, item)).Style(s.TextColor(s.Palette.TextMuted))
	}
	inactive := len(item.SubStats) > 0 && len(item.ActiveSubStats()) == 0
	secondary := t["secondary_attributes"]
	if inactive {
		secondary = t["secondary_attributes_inactive"]
	}
	equipmentStatGroup(p.catalog, printer, item.MainStats, t["main_attributes"], false)
	equipmentStatGroup(p.catalog, printer, item.SubStats, secondary, inactive)
}

func moduleUpgradeLabel(labels map[string]string, item nte.Module) string {
	return strings.NewReplacer("{current}", strconv.Itoa(item.Level), "{target}", strconv.Itoa(item.SimulatedMainStatLevel)).Replace(labels["module_upgrade_required"])
}
