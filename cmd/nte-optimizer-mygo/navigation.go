package main

import (
	"embed"
	"log"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
)

func applicationTheme() *ui.Theme {
	theme := ui.DarkTheme()
	theme.Background = s.Hex("#151b27")
	theme.Surface = s.Hex("#273244")
	theme.SurfaceHover = s.Hex("#2e3848")
	theme.SurfacePressed = s.Hex("#354052")
	theme.Border = s.Hex("#354052")
	theme.BorderStrong = s.Hex("#465166")
	theme.Text = s.Hex("#f1f4f8")
	theme.TextMuted = s.Hex("#b7c3d6")
	theme.Accent = s.Hex("#db2777")
	theme.AccentHover = s.Hex("#cc246f")
	theme.AccentPressed = s.Hex("#b81d61")
	theme.AccentText = s.Hex("#ffffff")
	// MyGo uses a different button style and padding when the accent fades.
	theme.InactiveAccent = s.Color{}
	theme.Focus = s.Hex("#ef9abd")
	theme.FontSize = 14
	theme.Radius = 7
	return theme
}

//go:embed navigation-icons/*.svg
var navigationIcons embed.FS

func navigationIcon(page string) (*ui.SVG, error) {
	data, err := navigationIcons.ReadFile("navigation-icons/" + page + ".svg")
	if err != nil {
		return nil, err
	}
	return ui.ParseSVG(data)
}

type navigationItem struct {
	page, title string
	detail      func() string
}

func (p prototype) navigation(page *ui.Signal[string], characters *ui.Signal[[]app.WorkspaceCharacter], equipment func() *app.EquipmentCatalog, model *importModel, setLanguage func(string), compact, narrow bool) {
	t := p.catalog.UI
	count := func(key string, n int) string { return strings.ReplaceAll(t[key], "{count}", strconv.Itoa(n)) }
	gearCounts := ui.NewMemo(func() [4]int {
		gear := equipment()
		if gear == nil {
			return [4]int{}
		}
		return [4]int{len(gear.Cartridges), len(gear.Modules), len(gear.Arcs), len(gear.Resources)}
	})
	items := []navigationItem{
		{"characters", t["nav_characters"], func() string { return count("nav_available", len(characters.Get())) }},
		{"builds", t["nav_builds"], func() string {
			saved := 0
			for _, character := range characters.Get() {
				if character.Build != nil {
					saved++
				}
			}
			return count("nav_saved", saved)
		}},
		{"account-buffs", t["nav_account_buffs"], func() string { return t["nav_account_buffs_detail"] }},
	}
	for i, id := range []string{"cartridges", "modules", "arcs", "resources"} {
		items = append(items, navigationItem{id, t["nav_"+id], func() string { return count("nav_owned", gearCounts.Get()[i]) }})
	}
	items = append(items, navigationItem{"import", t["nav_import"], func() string {
		summary := model.summary.Get()
		if summary.HasImport {
			return localizedDateTime(t, summary.ImportedAt, p.lang)
		}
		return t["nav_no_import"]
	}})
	navButton := func(item navigationItem, closeMenu func()) {
		isCurrent := func() bool {
			id := page.Get()
			return id == item.page || (id == "character-state" && item.page == "characters")
		}
		button := ui.Button("").Label(item.title).Style(s.Width(s.Fill), s.MinHeight(38), s.Padding(7, 9), s.BorderStyle(s.Solid), s.BorderWidth(1), s.Radius(7), s.Dynamic(func() s.Attr {
			if isCurrent() {
				return s.Of(s.Background(s.Hex("#3b273a")), s.BorderColor(s.Hex("#69435d")))
			}
			return s.Of(s.Background(s.Hex("#12161e")), s.BorderColor(s.Hex("#12161e")), s.Hover(s.Background(s.Hex("#202632"))))
		})).OnClick(func() {
			page.Set(item.page)
			if closeMenu != nil {
				closeMenu()
			}
		})
		ui.Watch(isCurrent, func(current, _ bool) {
			if current {
				button.Current(ui.CurrentPage)
			} else {
				button.Current(ui.CurrentNone)
			}
		})
		button.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
				ui.Box().Style(s.Width(3), s.Height(22), s.Radius(1), s.Dynamic(func() s.Attr {
					if isCurrent() {
						return s.Background(s.Palette.Accent)
					}
					return s.Background(s.Hex("#12161e"))
				}))
				icon, err := navigationIcon(item.page)
				if err != nil {
					log.Print(err)
				} else if compact {
					ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
				} else {
					ui.Box().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(7), s.Dynamic(func() s.Attr {
						if isCurrent() {
							return s.Background(s.Palette.BorderStrong)
						}
						return s.Background(s.Palette.Surface)
					})).Children(func() {
						ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Text))
					})
				}
				ui.Column().Style(s.Align(s.Start), s.Grow(1), s.Gap(3)).Children(func() {
					ui.Text(item.title).Style(s.FontWeight(s.Bold))
					if !compact && item.page == "import" {
						ui.Text(item.detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
				if !compact && item.page != "import" && item.page != "account-buffs" {
					ui.Text(func() string { return strings.Fields(item.detail())[0] }).Tooltip(item.detail).
						Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.Surface), s.Radius(5), s.Padding(2, 5))
				}
			})
		})
	}
	language := func() {
		options := []selectOption{{"fr", t["language_fr"]}, {"en", t["language_en"]}}
		choice := ui.NewSignal(p.lang)
		ui.Text(t["language"]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		optionSelect(ui.SelectBase(choice), func() []selectOption { return options }, t["language"], func() string {
			return t["language_"+choice.Get()]
		}, func(id string) bool { return choice.Get() == id })
		watchStrategyInput(choice, setLanguage)
	}
	inventory, account := items[3:7], []navigationItem{items[2], items[7]}
	groupContents := func(group []navigationItem, closeMenu func(), extra func()) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for _, item := range group {
				navButton(item, closeMenu)
			}
			if extra != nil {
				extra()
			}
		})
	}
	if compact {
		ui.Row().Role(ui.RoleNavigation).Label(t["build_planner"]).Style(s.Width(s.Fill), s.Padding(8, 14), s.Gap(6), s.Wrap(narrow), s.Background(s.Hex("#12161e"))).Children(func() {
			for _, item := range items[:2] {
				ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(130)).Children(func() { navButton(item, nil) })
			}
			menu := func(label string, group []navigationItem, extra func()) {
				open := ui.NewSignal(false)
				trigger := ui.Button("").Label(label).Expanded(open).Style(s.Grow(1), s.MinWidth(116), s.Height(38), s.Padding(5, 9), s.Dynamic(func() s.Attr {
					if slices.ContainsFunc(group, func(item navigationItem) bool { return item.page == page.Get() }) {
						return s.Of(s.Background(s.Palette.SurfacePressed), s.BorderColor(s.Palette.Accent))
					}
					return s.Of()
				})).
					OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold))
						disclosureMark(open)
					})
				})
				ui.Popover(trigger, open, func(panel ui.Element) {
					panel.Label(label).Style(s.Width(218), s.Padding(7)).Children(func() {
						groupContents(group, func() { open.Set(false) }, extra)
					})
				})
			}
			menu(t["nav_inventory"], inventory, nil)
			menu(t["nav_account"], account, language)
		})
		return
	}
	ui.Column().Style(s.Width(240), s.Height(s.Fill), s.Padding(15, 18), s.Gap(10), s.Background(s.Hex("#12161e")), s.BorderStyle(s.Solid), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(t["app_name"]).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		ui.Text(t["build_planner"]).Style(s.MaxWidth(172), s.FontSize(18), s.FontWeight(s.Bold))
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Role(ui.RoleNavigation).Label(t["build_planner"]).Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				for _, item := range items[:2] {
					navButton(item, nil)
				}
				group := func(label string, routes []navigationItem, extra func()) {
					disclosure := sectionDisclosure(ui.NewSignal(true), label, nil, s.Background(s.Transparent),
						s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.MinHeight(35), s.Padding(5, 9))
					disclosure.Panel(func(panel ui.Element) {
						panel.Style(s.Width(s.Fill)).Children(func() { groupContents(routes, nil, extra) })
					})
				}
				group(t["nav_inventory"], inventory, nil)
				group(t["nav_account"], account, language)
			})
		})
	})
}

func selectedBuildCharacter(selected int, characters []app.WorkspaceCharacter, profiles []app.ProfileSummary) int {
	if selected != 0 && slices.ContainsFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == selected }) {
		return selected
	}
	for _, character := range characters {
		if slices.ContainsFunc(profiles, func(p app.ProfileSummary) bool { return p.CharacterID == character.CharacterID }) {
			return character.CharacterID
		}
	}
	if len(characters) > 0 {
		return characters[0].CharacterID
	}
	return 0
}
