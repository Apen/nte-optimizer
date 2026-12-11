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
	theme.Background = s.Hex("#171b24")
	theme.Surface = s.Hex("#252d3a")
	theme.SurfaceHover = s.Hex("#2e3848")
	theme.SurfacePressed = s.Hex("#354052")
	theme.Border = s.Hex("#354052")
	theme.BorderStrong = s.Hex("#465166")
	theme.Text = s.Hex("#f1f4f8")
	theme.TextMuted = s.Hex("#aab5c5")
	theme.Accent = s.Hex("#db2777")
	theme.AccentHover = s.Hex("#e3448b")
	theme.AccentPressed = s.Hex("#b81d61")
	theme.AccentText = s.Hex("#ffffff")
	theme.Focus = s.Hex("#ef9abd")
	theme.FontSize = 14
	theme.Radius = 7
	return theme
}

//go:embed navigation-icons/*.svg
var navigationIcons embed.FS

func navigationIcon(page string) (*ui.SVG, error) {
	if page == "account-buffs" {
		page = "builds"
	}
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
	navButton := func(item navigationItem) {
		isCurrent := func() bool {
			id := page.Get()
			return id == item.page || (id == "character-state" && item.page == "characters")
		}
		padding := s.Padding(12, 10)
		if compact {
			padding = s.Padding(8, 10)
		}
		button := ui.Button("").Label(item.title).Style(s.Width(s.Fill), padding, s.BorderStyle(s.Solid), s.BorderWidth(1), s.Radius(8), s.Dynamic(func() s.Attr {
			if isCurrent() {
				return s.Of(s.Background(s.Hex("#293243")), s.BorderColor(s.Palette.Border))
			}
			return s.Of(s.Background(s.Hex("#12161e")), s.BorderColor(s.Hex("#12161e")), s.Hover(s.Background(s.Hex("#202632"))))
		})).OnClick(func() { page.Set(item.page) })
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
					ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Dynamic(func() s.Attr {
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
					if !compact {
						ui.Text(item.detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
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
	if compact {
		columns := 3
		if narrow {
			columns = 2
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 18), s.Gap(12), s.Align(s.End), s.Background(s.Hex("#12161e"))).Children(func() {
			ui.Column().Role(ui.RoleNavigation).Label(t["build_planner"]).Style(s.Grow(1), s.Gap(4)).Children(func() {
				for row := range slices.Chunk(items, columns) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
						for _, item := range row {
							ui.Column().Style(s.Grow(1), s.Width(0)).Children(func() { navButton(item) })
						}
						for range columns - len(row) {
							ui.Box().Style(s.Grow(1), s.Width(0))
						}
					})
				}
			})
			ui.Column().Style(s.Width(144), s.NoShrink(true), s.Gap(5)).Children(language)
		})
		return
	}
	ui.Column().Style(s.Width(240), s.Height(s.Fill), s.Padding(15, 18), s.Gap(10), s.Background(s.Hex("#12161e")), s.BorderStyle(s.Solid), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(t["app_name"]).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		ui.Text(t["build_planner"]).Style(s.MaxWidth(172), s.FontSize(18), s.FontWeight(s.Bold))
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Role(ui.RoleNavigation).Label(t["build_planner"]).Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				for _, item := range items {
					if item.page == "import" {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
					}
					navButton(item)
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		language()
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
