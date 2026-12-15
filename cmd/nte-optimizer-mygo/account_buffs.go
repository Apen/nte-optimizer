package main

import (
	"log"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

type bonusCard struct {
	name, source string
	stats        []nte.Stat
}

func (p prototype) accountBuffs() {
	page, err := app.LoadAccountBuffPage(p.workspace, p.service.DataDir, p.lang)
	if err != nil {
		log.Print(err)
		accountBuffsView(nil, p.catalog, p.lang)
		return
	}
	accountBuffsView(&page, p.catalog, p.lang)
}

func accountBuffsView(page *app.AccountBuffPage, catalog locale.PresentationCatalog, lang string) {
	t := catalog.UI
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(18)).Children(func() {
			ui.Text(t["nav_account_buffs"]).Role(ui.RoleHeading).Level(1).Style(s.FontSize(29), s.FontWeight(s.Bold))
			ui.Text(t["buff_information_help"]).Style(s.TextColor(s.Palette.TextMuted))
			if page == nil {
				ui.Text(t["account_buffs_error"]).Role(ui.RoleAlert).Style(s.TextColor(s.Hex("#fca5a5")))
				return
			}
			accountBuffSections(*page, catalog, lang)
		})
	})
}

func accountBuffSections(page app.AccountBuffPage, catalog locale.PresentationCatalog, lang string) {
	t := catalog.UI
	furniture := make([]bonusCard, 0, len(page.DetectedFurnitureIDs))
	for _, option := range page.Furniture {
		if !slices.Contains(page.DetectedFurnitureIDs, option.ID) {
			continue
		}
		level := "—"
		if option.Level != 0 {
			level = strconv.Itoa(option.Level)
		}
		furniture = append(furniture, bonusCard{source: strings.ReplaceAll(t["buff_source_scan_level"], "{level}", level), stats: option.Stats})
	}
	var training []bonusCard
	if option := page.PukaTraining; option != nil {
		training = []bonusCard{{name: strings.ReplaceAll(t["buff_puka_rank"], "{rank}", strconv.FormatUint(uint64(option.Rank), 10)), stats: option.Stats}}
	}
	bonds := make([]bonusCard, 0, len(page.Characters))
	for _, character := range page.Characters {
		if !character.BondBonusActive || len(character.BondStats) == 0 {
			continue
		}
		source := ""
		if character.BondLevel != nil {
			source = strings.ReplaceAll(t["buff_bond_source"], "{level}", strconv.Itoa(*character.BondLevel))
		}
		bonds = append(bonds, bonusCard{name: character.Name, source: source, stats: character.BondStats})
	}
	printer := message.NewPrinter(language.Make(lang))
	section := func(title, empty string, cards []bonusCard, cardWidth float32) {
		ui.Column().Role(ui.RoleRegion).Label(title).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(title).Role(ui.RoleHeading).Level(2).Style(s.FontSize(18), s.FontWeight(s.Bold))
			if len(cards) == 0 {
				ui.Text(empty).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1040), s.Gap(10), s.Wrap(true)).Children(func() {
				for _, card := range cards {
					ui.Column().Style(s.Width(cardWidth), s.NoShrink(true), s.Padding(14), s.Gap(7), s.Radius(8), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
						if card.name != "" {
							ui.Text(card.name).Role(ui.RoleHeading).Level(3).Style(s.FontWeight(s.Bold))
						}
						for _, stat := range card.stats {
							ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text(firstLabel(catalog.Stats[stat.PropertyID], stat.PropertyID))
								ui.Text("+"+statDisplay(printer, stat)).Style(s.TextColor(s.Hex("#6ee7b7")), s.FontSize(16), s.FontWeight(s.Bold))
							})
						}
						if card.source != "" {
							ui.Text(card.source).Style(s.TextColor(s.Palette.TextMuted))
						}
					})
				}
			})
		})
	}
	viewport := ui.Current().Size()
	wide := ui.NewMemo(func() bool { return viewport.Get().Width >= 1180 })
	showFurniture := func() { section(t["account_furniture"], t["buff_no_furniture"], furniture, 240) }
	showTraining := func() { section(t["account_puka_training"], t["buff_puka_rank_missing"], training, 285) }
	showBonds := func() { section(t["account_bond"], t["buff_no_bond"], bonds, 240) }
	ui.Dynamic(func() {
		if wide.Get() {
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1060), s.Gap(16), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(20)).Children(func() {
					showFurniture()
					showBonds()
				})
				ui.Column().Style(s.Width(285), s.NoShrink(true)).Children(showTraining)
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
			showFurniture()
			showTraining()
			showBonds()
		})
	})
}

func statDisplay(printer *message.Printer, stat nte.Stat) string {
	if stat.Percent {
		return printer.Sprintf("%.1f %%", 100*stat.Value)
	}
	if math.Trunc(stat.Value) == stat.Value {
		return printer.Sprintf("%.0f", stat.Value)
	}
	return printer.Sprintf("%.1f", stat.Value)
}
