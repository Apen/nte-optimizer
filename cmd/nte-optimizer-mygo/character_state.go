package main

import (
	"log"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
)

func (p prototype) characterState(id int, back func()) {
	t := p.catalog.UI
	window := ui.Current()
	state := ui.NewSignal[*app.CharacterGameState](nil)
	failure := ui.NewSignal("")
	disposed := false
	ui.OnCleanup(func() { disposed = true })
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		snapshot, err := app.LoadCharacterGameState(p.workspace, p.service.DataDir, id, p.lang)
		if err != nil {
			log.Print(err)
		}
		window.Post(func() {
			if disposed {
				return
			}
			if err != nil {
				failure.Set(applicationErrorLabel(t, err))
				return
			}
			state.Set(&snapshot)
		})
	}()
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(14)).Children(func() {
			ui.Button(t["back_characters"]).Style(s.AlignSelf(s.Start)).OnClick(back)
			ui.Dynamic(func() {
				switch {
				case failure.Get() != "":
					ui.Text(failure).Role(ui.RoleAlert).Style(s.TextColor(s.Hex("#fca5a5")))
				case state.Get() != nil:
					p.characterSnapshot(*state.Get())
				default:
					ui.Text(t["loading_imported_state"]).Role(ui.RoleStatus)
				}
			})
		})
	})
}

func applicationErrorLabel(t map[string]string, err error) string {
	code := strings.TrimPrefix(apperrors.ForClient(err).Error(), "nte:")
	return firstLabel(t["error_"+code], t["error_operation_failed"])
}

func (p prototype) characterSnapshot(snapshot app.CharacterGameState) {
	t := p.catalog.UI
	printer := message.NewPrinter(language.Make(p.lang))
	character := snapshot.Character
	card := s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(14), s.Radius(10), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	ui.Row().Style(card, s.Align(s.Start), s.Wrap(true)).Children(func() {
		p.gameImage(assetFile("characters", strconv.Itoa(character.CharacterID)), character.Name, 240, 240, true)
		ui.Column().Style(s.Grow(1), s.MinWidth(240), s.Gap(9)).Children(func() {
			ui.Text(t["state_in_game"]).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(character.Name).Role(ui.RoleHeading).Level(1).Style(s.FontSize(32), s.FontWeight(s.Bold))
			details := []string{t["level"] + " " + strconv.Itoa(character.Level), t["breakthrough"] + " " + strconv.Itoa(character.BreakthroughLevel)}
			if character.BondLevel != nil {
				details = append(details, t["bond_level"]+" "+strconv.Itoa(*character.BondLevel))
			}
			ui.Text(strings.Join(details, " · "))
			if parsed, err := time.Parse(time.RFC3339, snapshot.ImportedAt); err == nil {
				ui.Text(strings.ReplaceAll(t["import_date"], "{date}", localizedDateTime(t, parsed, p.lang))).Style(s.TextColor(s.Palette.TextMuted))
			}
			if len(character.RecordedAwakeningLevels) > 0 {
				stages := make([]string, 0, len(character.RecordedAwakeningLevels))
				for _, level := range character.RecordedAwakeningLevels {
					stages = append(stages, t["awakening_short"]+strconv.Itoa(level))
				}
				ui.Text(t["awakenings"] + " · " + strings.Join(stages, ", ")).Style(s.TextColor(s.Hex("#fde68a")))
			}
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				for _, skill := range character.Skills {
					title := skillTitle(p.catalog, skill)
					ui.Column().Style(s.MinWidth(120), s.Padding(8), s.Gap(3), s.Radius(7), s.Background(s.Hex("#171b24"))).Children(func() {
						ui.Text(title).Style(s.TextColor(s.Palette.TextMuted))
						ui.Text(strings.ReplaceAll(t["skill_level"], "{level}", strconv.Itoa(skill.Level))).Style(s.FontWeight(s.Bold))
					})
				}
			})
			passives := passiveLabels(p.catalog, character.PassiveReferences)
			if len(passives) == 0 {
				ui.Text(t["no_active_passives"]).Style(s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(t["active_passives"]).Style(s.FontWeight(s.Bold))
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					for _, name := range passives {
						ui.Text("✓ "+name).Style(s.Padding(7), s.Radius(6), s.Background(s.Hex("#17352f")), s.TextColor(s.Hex("#a7f3d0")))
					}
				})
			}
		})
	})
	currentGameStats(snapshot.ObservedPanelStats, snapshot.Stats, p.catalog, p.lang)
	ui.Text(t["equipped_gear"]).Role(ui.RoleHeading).Level(2).Style(s.FontSize(20), s.FontWeight(s.Bold))
	ui.Row().Style(s.Gap(10), s.Align(s.Start), s.Wrap(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(250)).Children(func() {
			if snapshot.Weapon == nil {
				resultGearCard(func() { ui.Text(t["no_arc_equipped"]) })
				return
			}
			weapon := snapshot.Weapon
			name := firstLabel(weapon.Name, weapon.ForkID)
			equipmentCard(name, func() {
				equipmentCardHeader("arcs", func() {
					p.gameImage(assetFile("forks", weapon.ForkID), name, 48, 48, true)
					ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(t["equipped_arc"]).Style(s.TextColor(s.Palette.TextMuted))
						ui.Text(name).Style(s.FontSize(15), s.FontWeight(s.Bold))
						ui.Text(strings.Join([]string{t["level"] + " " + strconv.Itoa(weapon.Level), t["breakthrough"] + " " + strconv.Itoa(weapon.Breakthrough), t["refinement"] + " " + strconv.Itoa(weapon.Star)}, " · ")).Style(s.TextColor(s.Palette.TextMuted))
					})
				})
				key := weapon.ForkID + "_" + strconv.Itoa(weapon.Star)
				if text := p.catalog.ForkEffects[key]; text != "" {
					arcCardEffect(t["arc_effect"], func() { p.gameEffectText(text, p.catalog.ForkEffectParameters[key], printer) })
				}
			})
		})
		if len(snapshot.Cartridges) == 0 {
			ui.Column().Style(s.Grow(1), s.MinWidth(250), s.Padding(12), s.Radius(8), s.Background(s.Hex("#202632"))).Children(func() { ui.Text(t["no_cartridge_equipped"]) })
		}
		for _, item := range snapshot.Cartridges {
			p.equippedPiece("cartridges", character.CharacterID, firstLabel(item.SetName, item.SetID), assetFile("equipment/core", item.GameItemID), t["level"]+" "+strconv.Itoa(item.Level), character.Name, item.MainStats, item.SubStats, false, setTierDescriptions(p.catalog, item.SetID), printer)
		}
	})
	pieceKey := "piece_many"
	if len(snapshot.Modules) == 1 {
		pieceKey = "piece_one"
	}
	ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		ui.Text(t["equipped_modules"]).Role(ui.RoleHeading).Level(2).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(strconv.Itoa(len(snapshot.Modules)) + " " + t[pieceKey]).Style(s.TextColor(s.Palette.TextMuted))
	})
	if len(snapshot.Modules) == 0 {
		ui.Text(t["no_module_equipped"])
	}
	viewport := ui.Current().Size()
	columns := ui.NewMemo(func() int { return equipmentColumns(viewport.Get().Width) })
	ui.Dynamic(func() {
		count := columns.Get()
		for start := 0; start < len(snapshot.Modules); start += count {
			row := snapshot.Modules[start:min(start+count, len(snapshot.Modules))]
			cardGridRow(count, len(row), func(i int) {
				item := row[i]
				title := strings.ReplaceAll(t["module_label"], "{number}", strconv.Itoa(start+i+1)) + " · " + firstLabel(p.catalog.Geometries[item.Geometry], item.Geometry)
				meta := t["level"] + " " + strconv.Itoa(item.Level)
				if placement := item.EquippedPlacement; placement != nil {
					meta += " · " + t["row"] + " " + strconv.Itoa(placement.Row) + ", " + t["column"] + " " + strconv.Itoa(placement.Column)
				}
				p.equippedPiece("modules", character.CharacterID, title, assetFile("equipment/module", item.GameItemID), meta, character.Name, item.MainStats, item.SubStats, item.Level == 0 && item.SimulatedMainStatLevel == 0, nil, printer)
			})
		}
	})
	if effects := character.ObservedAtLogin.ActiveEquipmentBuffs; len(effects) > 0 {
		ui.Column().Style(card, s.Background(s.Hex("#17352f"))).Children(func() {
			ui.Text(t["observed_bonuses"]).Role(ui.RoleHeading).Level(2).Style(s.FontWeight(s.Bold))
			for _, effect := range effects {
				ui.Text(effect.SetName).Style(s.FontWeight(s.Bold))
				desc := firstLabel(p.catalog.SetEffects[effect.SetID+"_"+strconv.Itoa(effect.Pieces)], effect.Effect)
				p.gameEffectText(desc, nil, printer)
			}
		})
	}
}

func skillTitle(catalog locale.PresentationCatalog, skill decoded.CharacterSkill) string {
	name := firstLabel(catalog.Abilities[skill.AbilityID], skill.Category)
	switch name {
	case "Ability.Melee":
		return catalog.UI["skill_basic_attack"]
	case "Ability.Skill":
		return catalog.UI["skill_ability"]
	case "Ability.UltraSkill":
		return catalog.UI["skill_ultimate"]
	case "Ability.QTE":
		return catalog.UI["skill_qte"]
	}
	return name
}

var passiveNumber = regexp.MustCompile(`(?i)_Passive_?(\d+)$`)
var effectParameter = regexp.MustCompile(`\{(\d+)\}`)

func passiveLabels(catalog locale.PresentationCatalog, references []string) []string {
	labels := make([]string, 0, len(references))
	for i, reference := range references {
		value := catalog.Abilities[reference]
		if value == "" {
			number := strconv.Itoa(i + 1)
			if match := passiveNumber.FindStringSubmatch(reference); len(match) > 1 {
				number = match[1]
			}
			value = strings.ReplaceAll(catalog.UI["numbered_passive"], "{number}", number)
		}
		labels = append(labels, value)
	}
	return labels
}

func formatGameEffect(text string, parameters []decoded.ForkEffectParameter, printer *message.Printer) (string, bool) {
	unresolved := false
	text = strings.NewReplacer("<lv>", "", "</>", "").Replace(text)
	rendered := effectParameter.ReplaceAllStringFunc(text, func(token string) string {
		index, err := strconv.Atoi(token[1 : len(token)-1])
		if err != nil || index >= len(parameters) {
			unresolved = true
			return "…"
		}
		value := parameters[index]
		scale, suffix, digits := 1., "", 3
		if value.IsPercent {
			scale, suffix, digits = 100, " %", 1
		}
		raw := strconv.FormatFloat(value.Value*scale, 'f', digits, 64)
		if dot := strings.IndexByte(raw, '.'); dot >= 0 {
			digits = len(strings.TrimRight(raw[dot+1:], "0"))
		}
		return printer.Sprintf("%.*f", digits, value.Value*scale) + suffix
	})
	return rendered, unresolved
}

func (p prototype) gameEffectText(text string, parameters []decoded.ForkEffectParameter, printer *message.Printer) {
	shown, unresolved := formatGameEffect(text, parameters, printer)
	if shown != "" {
		ui.Text(shown)
	}
	if unresolved {
		ui.Text(p.catalog.UI["effect_values_unresolved"]).Style(s.TextColor(s.Palette.TextMuted))
	}
}

func (p prototype) equippedPiece(kind string, ownerID int, title, asset, meta, owner string, main, sub []nte.Stat, inactive bool, effects []string, printer *message.Printer) {
	t := p.catalog.UI
	ui.Column().Style(s.Grow(1), s.MinWidth(245)).Children(func() {
		equipmentCard(title, func() {
			equipmentCardHeader(kind, func() {
				p.gameImage(asset, title, 52, 52, true)
				ui.Column().Style(s.Gap(4), s.Width(0), s.Grow(1)).Children(func() {
					ui.Text(title).Style(s.FontWeight(s.Bold))
					ui.Text(meta).Style(s.TextColor(s.Palette.TextMuted))
					p.characterPill(ownerID, owner)
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
				primary := t["main_attributes"]
				if kind == "cartridges" {
					primary = t["main_attribute"]
				}
				secondary := t["secondary_attributes"]
				if inactive {
					secondary = t["secondary_attributes_inactive"]
				}
				equipmentStatGroup(p.catalog, printer, main, primary, false)
				equipmentStatGroup(p.catalog, printer, sub, secondary, inactive)
				for _, effect := range effects {
					p.gameEffectText(effect, nil, printer)
				}
			})
		})
	})
}
func (p prototype) gameImage(asset, label string, width, height float32, enlarge bool) {
	if asset == "" || p.service.DataDir == "" {
		return
	}
	raw, err := os.ReadFile(datafiles.New(p.service.DataDir).Game("images", asset))
	if err != nil {
		if !os.IsNotExist(err) {
			log.Print(err)
		}
		return
	}
	picture, err := ui.DecodeBitmap(raw)
	if err != nil {
		log.Print(err)
		return
	}
	if !enlarge {
		ui.Image(picture).Style(s.Width(width), s.Height(height))
		return
	}
	open := ui.NewSignal(false)
	trigger := ui.Button("").Label(p.catalog.UI["enlarge_image"] + " · " + label).Style(s.Padding(4)).OnClick(func() { open.Set(true) })
	trigger.Children(func() { ui.Image(picture).Style(s.Width(width), s.Height(height)) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Label(label).Style(s.Width(440), s.Padding(12), s.Gap(7), s.Align(s.Center)).Children(func() {
			ui.Image(picture).Style(s.Width(400), s.Height(405))
			ui.Text(label)
			ui.Button(p.catalog.UI["mygo_close"]).OnClick(func() { open.Set(false) })
		})
	})
}

func currentGameStats(observed *decoded.CharacterStats, calculated *optimizer.StatSummary, catalog locale.PresentationCatalog, lang string) {
	t := catalog.UI
	printer := message.NewPrinter(language.Make(lang))
	sorter := collate.New(language.Make(lang))
	stats := panelStats(observed, calculated)
	sortLabel := func(stat nte.Stat) string { return firstLabel(catalog.Stats[stat.PropertyID], stat.PropertyID) }
	slices.SortFunc(stats, func(a, b nte.Stat) int {
		if order := sorter.CompareString(sortLabel(a), sortLabel(b)); order != 0 {
			return order
		}
		return strings.Compare(a.PropertyID, b.PropertyID)
	})
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(8), s.Background(s.Hex("#202632"))).Children(func() {
		if observed == nil && calculated == nil {
			ui.Text(t["no_stats_available"])
			return
		}
		ui.Text(t["current_stats"]).Role(ui.RoleHeading).Level(2).Style(s.FontSize(20), s.FontWeight(s.Bold))
		key := "current_stats_description"
		if observed != nil {
			key = "observed_panel_stats_description"
		}
		ui.Text(t[key]).Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1020), s.Gap(7), s.Wrap(true)).Children(func() {
			for _, stat := range stats {
				value := stat.Value
				switch stat.PropertyID {
				case "HPFinal", "AtkFinal", "DefFinal", "Endurance", "MagBase", "UnbalIntensityBase":
					value = math.Floor(value + .5)
				}
				stat.Value = value
				ui.Column().Style(s.Width(300), s.NoShrink(true), s.Padding(8), s.Gap(3), s.Radius(6), s.Background(s.Hex("#171b24"))).Children(func() {
					ui.Text(sortLabel(stat)).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(statDisplay(printer, stat)).Style(s.FontSize(18), s.FontWeight(s.Bold))
				})
			}
		})
	})
}

func panelStats(observed *decoded.CharacterStats, calculated *optimizer.StatSummary) []nte.Stat {
	stats := []nte.Stat{}
	add := func(id string, value *float64) {
		if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
			return
		}
		stats = append(stats, nte.Stat{PropertyID: id, Value: *value, Percent: displayPercent(id)})
	}
	if observed != nil {
		if observed.MaxHP != 0 {
			add("HPFinal", &observed.MaxHP)
		}
		add("AtkFinal", observed.Attack)
		add("DefFinal", observed.Defense)
		add("Endurance", observed.Endurance)
		add("CritBase", observed.CritRate)
		add("CritDamageBase", observed.CritDamage)
		add("ChargeGetEfficiencyBase", observed.ChargeEfficiency)
		add("MagBase", observed.CycleIntensity)
		add("UnbalIntensityBase", observed.BreakIntensity)
		add("DamageUpGeneralBase", observed.UniversalDMGBonus)
		add("ElementalDMGBonus", observed.ElementalDMGBonus)
		return stats
	}
	if calculated == nil {
		return stats
	}
	for id, value := range calculated.Derived {
		switch id {
		case "AtkBase", "AtkUp", "AtkAdd", "DefBase", "DefUp", "DefAdd", "HPMaxBase", "HPMaxUp", "HPMaxAdd", "HPUp", "DefenseIgnoreBase":
			continue
		}
		add(id, &value)
	}
	return stats
}

func displayPercent(id string) bool {
	switch id {
	case "CritBase", "CritDamageBase", "DamageUpGeneralBase", "DamageUpIncantationBase", "DamageUpChaosBase", "DamageUpCosmosBase", "DamageUpLakshanaBase", "DamageUpNatureBase", "DamageUpPsycheBase", "DamageUpPsychicallyBase", "ElementalDMGBonus", "AtkUp", "HPMaxUp", "HPUp", "DefUp", "HealUp", "ShieldEfficiency", "DefenseIgnoreBase", "ChargeGetEfficiencyBase", "ResistanceIgnoreChaosBase", "ResistanceIgnoreCosmosBase":
		return true
	}
	return false
}

func compactSkillLevels(skills []decoded.CharacterSkill) string {
	levels := make([]string, 0, 4)
	for _, kind := range []string{"Ability.Melee", "Ability.Skill", "Ability.UltraSkill", "Ability.QTE"} {
		index := slices.IndexFunc(skills, func(skill decoded.CharacterSkill) bool {
			return skill.Category == kind || strings.HasPrefix(skill.Category, kind+".")
		})
		if index < 0 {
			break
		}
		levels = append(levels, strconv.Itoa(skills[index].Level))
	}
	if len(levels) == 4 {
		return strings.Join(levels, "/")
	}
	if len(skills) == 4 && !slices.ContainsFunc(skills, func(skill decoded.CharacterSkill) bool {
		return skill.Category != "#0" || skill.Level != skills[0].Level
	}) {
		return strings.Repeat(strconv.Itoa(skills[0].Level)+"/", 3) + strconv.Itoa(skills[0].Level)
	}
	return ""
}
