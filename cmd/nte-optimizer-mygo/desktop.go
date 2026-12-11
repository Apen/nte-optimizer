package main

import (
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/atomicfile"
	"nte-optimizer/internal/desktopscan"
	"nte-optimizer/internal/locale"
)

type characterPageActions struct {
	portrait func(app.WorkspaceCharacter)
	save     func([]int) error
	build    func(int)
	state    func(int)
	selectID func(int)
}

func (p prototype) desktop() {
	p.searchOptions = newBuildSearchOptions()
	p.buildSession = newBuildSession()
	catalog := ui.NewSignalFunc(p.catalog, nil)
	page := ui.NewSignal("characters")
	selected := ui.NewSignal(0)
	update := p.checkUpdate()
	imported := ui.NewSignal(0)
	accountImport := p.accountImport(func() string { return catalog.Peek().Locale }, func() {
		p.buildSession.clearResult()
		imported.Update(func(value int) int { return value + 1 })
	}, desktopscan.Run)
	window := ui.Current()
	window.SetTheme(applicationTheme())
	ui.Dynamic(func() {
		current := p
		current.catalog = catalog.Get()
		current.lang = current.catalog.Locale
		current.desktopLanguage(page, selected, imported, accountImport, func(lang string) {
			if lang == current.lang {
				return
			}
			next, err := locale.LoadPresentation(current.service.DataDir, lang)
			if err != nil {
				log.Print(err)
				return
			}
			if err := atomicfile.Write(filepath.Join(p.workspace, "mygo-language"), []byte(lang), 0600); err != nil {
				log.Print(err)
			}
			if p.buildSession.running.Peek() || p.buildSession.report.Peek() != nil {
				p.buildSession.clearResult()
			}
			catalog.Set(next)
		})
		updateDialog(update, current.catalog.UI, window.OpenURL)
	})
}

func (p prototype) desktopLanguage(page *ui.Signal[string], selected *ui.Signal[int], imported *ui.Signal[int], accountImport *importModel, setLanguage func(string)) {
	if p.buildSession == nil {
		p.buildSession = newBuildSession()
	}
	selectCharacter := func(id int) {
		p.buildSession.selectCharacter(id)
		selected.Set(id)
	}
	t := p.catalog.UI
	characters := ui.NewSignalFunc([]app.WorkspaceCharacter(nil), nil)
	workspace, err := app.LoadBuildWorkspace(p.workspace, p.service.DataDir, p.lang)
	if err != nil {
		log.Print(err)
	} else {
		characters = ui.NewSignalFunc(workspace.Characters, nil)
	}
	workspaceError := ui.NewSignal(err != nil)
	equipment := ui.NewMemo(func() *app.EquipmentCatalog {
		imported.Get()
		gear, err := app.LoadEquipmentCatalog(p.workspace, p.service.DataDir, p.lang)
		if err != nil {
			log.Print(err)
			return nil
		}
		return &gear
	})
	reloadCharacters := func() {
		next, err := app.LoadBuildWorkspace(p.workspace, p.service.DataDir, p.lang)
		if err != nil {
			log.Print(err)
		} else {
			characters.Set(next.Characters)
		}
		workspaceError.Set(err != nil)
	}
	lastImport := imported.Peek()
	ui.Watch(imported.Get, func(value, _ int) {
		if value != lastImport {
			lastImport = value
			reloadCharacters()
		}
	})
	watchStrategyInput(page, func(value string) {
		if value != "import" {
			accountImport.duration.Set(defaultScanDuration)
			accountImport.retain.Set(false)
			accountImport.diagnostics.Set(false)
		}
	})
	width := ui.Current().Size()
	compact := ui.NewMemo(func() bool { return width.Get().Width < 1024 })
	narrow := ui.NewMemo(func() bool { return width.Get().Width < 720 })
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
		if compact.Get() {
			return s.Direction(s.Vertical)
		}
		return s.Direction(s.Horizontal)
	})).Children(func() {
		ui.Dynamic(func() {
			p.navigation(page, characters, equipment.Get, accountImport, setLanguage, compact.Get(), narrow.Get())
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				switch page.Get() {
				case "cartridges", "modules", "arcs", "resources":
					p.inventory(page.Peek(), characters.Peek(), equipment.Get())
				case "import":
					importView(accountImport, t, p.lang)
				case "account-buffs":
					imported.Get()
					p.accountBuffs()
				case "builds":
					imported.Get()
					characterID := selectedBuildCharacter(selected.Peek(), characters.Peek(), p.profiles)
					p.optimizerView(characterID, reloadCharacters)
				case "character-state":
					imported.Get()
					p.characterState(selected.Peek(), func() { page.Set("characters") })
				default:
					if workspaceError.Get() {
						ui.Text(t["error"])
						return
					}
					charactersPage(p.catalog, characters, selected, characterPageActions{
						portrait: func(character app.WorkspaceCharacter) {
							p.gameImage(assetFile("characters", strconv.Itoa(character.CharacterID)), character.Name, 52, 52, false)
						},
						save: func(ids []int) error {
							_, err := app.SaveCharacterPriority(p.workspace, ids)
							return err
						},
						build:    func(id int) { selectCharacter(id); page.Set("builds") },
						state:    func(id int) { selectCharacter(id); page.Set("character-state") },
						selectID: selectCharacter,
					})
				}
			})
		})
	})
}

func charactersPage(catalog locale.PresentationCatalog, characters *ui.Signal[[]app.WorkspaceCharacter], selected *ui.Signal[int], actions characterPageActions) {
	t := catalog.UI
	query := ui.NewSignal("")
	saveError := ui.NewSignal(false)
	move := func(source, target int) {
		ordered := reorderCharacters(characters.Peek(), source, target)
		if ordered == nil {
			return
		}
		ids := make([]int, len(ordered))
		for i, character := range ordered {
			ids[i] = character.CharacterID
		}
		if err := actions.save(ids); err != nil {
			log.Print(err)
			saveError.Set(true)
			return
		}
		saveError.Set(false)
		characters.Set(ordered)
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(22, 36), s.Gap(19)).Children(func() {
			ui.Text(t["team_priority_title"]).Style(s.FontSize(42), s.FontWeight(s.Bold))
			ui.Text(t["team_priority_description"]).Style(s.TextColor(s.Palette.TextMuted))
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(14), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(240), s.Gap(3)).Children(func() {
						ui.Text(t["character_order_title"]).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(t["character_order_description"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					ui.TextInput(query).Placeholder(t["search_character_placeholder"]).Label(t["search_character_placeholder"]).Style(s.Width(240))
				})
				ui.Show(saveError, func() { ui.Text(t["character_order_save_failed"]).Role(ui.RoleAlert) })
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					visible := ui.NewMemoFunc(func() []app.WorkspaceCharacter {
						all := characters.Get()
						needle := strings.ToLower(strings.TrimSpace(query.Get()))
						matches := make([]app.WorkspaceCharacter, 0, len(all))
						for _, character := range all {
							if strings.Contains(strings.ToLower(character.Name), needle) {
								// The priority is bound separately so reordering keeps the row and its focus.
								character.Priority = 0
								matches = append(matches, character)
							}
						}
						return matches
					}, nil)
					ui.For(visible.Get, func(character app.WorkspaceCharacter) int { return character.CharacterID }, func(character app.WorkspaceCharacter) {
						characterRow(catalog, character, characters, selected, actions, move)
					})
					ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
						ui.Text(func() string { return strings.ReplaceAll(t["no_character_match"], "{query}", query.Get()) }).Style(s.Padding(16), s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})
	})

}

func characterRow(catalog locale.PresentationCatalog, character app.WorkspaceCharacter, characters *ui.Signal[[]app.WorkspaceCharacter], selected *ui.Signal[int], actions characterPageActions, move func(int, int)) {
	t := catalog.UI
	id := character.CharacterID
	position := ui.NewMemo(func() int {
		return slices.IndexFunc(characters.Get(), func(item app.WorkspaceCharacter) bool { return item.CharacterID == id })
	})
	dragTarget := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	dragCursor := s.Dynamic(func() s.Attr {
		if dragging.Get() {
			return s.Cursor(s.CursorGrabbing)
		}
		return s.Cursor(s.CursorGrab)
	})
	moveBy := func(offset int) {
		all := characters.Peek()
		target := position.Peek() + offset
		if target >= 0 && target < len(all) {
			move(id, all[target].CharacterID)
		}
	}
	active := func() bool {
		current := selected.Get()
		return current == id || (current == 0 && position.Get() == 0)
	}
	row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(70), s.Padding(6, 5), s.Gap(7), s.Align(s.Center), s.BorderStyle(s.Solid), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.Dynamic(func() s.Attr {
		if dragTarget.Get() {
			return s.Of(s.Background(s.Hex("#293243")), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
		}
		if active() {
			return s.Background(s.Hex("#293243"))
		}
		return s.Background(s.Hex("#202632"))
	}), s.Dynamic(func() s.Attr {
		if dragging.Get() {
			return s.Opacity(.5)
		}
		return s.Opacity(1)
	})).OnClick(func() {
		if actions.selectID != nil {
			actions.selectID(id)
		} else {
			selected.Set(id)
		}
	})
	row.OnDragOver(func(source int, over bool) { dragTarget.Set(over && source != id) }).OnDrop(func(source int, _ ui.Point) { move(source, id) })
	row.Children(func() {
		ui.Box().Style(s.Width(2), s.Height(48), s.Dynamic(func() s.Attr {
			if active() {
				return s.Background(s.Palette.Accent)
			}
			return s.Background(s.Hex("#202632"))
		}))
		ui.Box().Drag(id).OnDragging(dragging.Set).Style(dragCursor).
			Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), s.Background(s.Hex("#171b24"))).
			Children(func() {
				ui.Text(func() string { return strconv.Itoa(position.Get() + 1) }).Style(s.FontWeight(s.Bold))
			})
		ui.Column().Drag(id).OnDragging(dragging.Set).Style(dragCursor).Style(s.Gap(2), s.Padding(1)).Children(func() {
			for range 3 {
				ui.Row().Style(s.Gap(2)).Children(func() {
					for range 2 {
						ui.Box().Style(s.Width(2), s.Height(2), s.Radius(1), s.Background(s.Palette.TextMuted))
					}
				})
			}
		})
		ui.Button("↑").Label(t["move_up"] + " · " + character.Name).Disabled(func() bool { return position.Get() <= 0 }).OnClick(func() { moveBy(-1) })
		ui.Button("↓").Label(t["move_down"] + " · " + character.Name).Disabled(func() bool { return position.Get() >= len(characters.Get())-1 }).OnClick(func() { moveBy(1) })
		if actions.portrait != nil {
			ui.Box().Drag(id).OnDragging(dragging.Set).Style(dragCursor).Children(func() { actions.portrait(character) })
		}
		ui.Column().Drag(id).OnDragging(dragging.Set).Style(dragCursor).Style(s.Grow(1), s.MinWidth(95), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(character.Name).Style(s.FontWeight(s.Bold))
				if character.Build != nil {
					ui.Text(t["build_saved"]).Style(s.Padding(3, 5), s.Radius(6), s.Background(s.Palette.SurfacePressed), s.FontSize(10))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
				style := s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Text(strings.ReplaceAll(t["skill_level"], "{level}", strconv.Itoa(character.Level))).Style(style)
				appendDetail := func(value string) ui.Element {
					return ui.Text("· " + value).Style(style)
				}
				if len(character.RecordedAwakeningLevels) > 0 {
					levels := make([]string, len(character.RecordedAwakeningLevels))
					for i, level := range character.RecordedAwakeningLevels {
						levels[i] = t["awakening_short"] + strconv.Itoa(level)
					}
					text := strings.Join(levels, ", ")
					appendDetail(text).Tooltip(strings.ReplaceAll(t["recorded_awakening_levels"], "{levels}", text))
				}
				if arc := character.EquippedArc; arc != nil {
					appendDetail(arc.Name + " " + strings.ReplaceAll(t["skill_level"], "{level}", strconv.Itoa(arc.Level)))
				}
				if levels := compactSkillLevels(character.Skills); levels != "" {
					labels := []string{t["skill_basic_attack"], t["skill_ability"], t["skill_ultimate"], t["skill_qte"]}
					appendDetail(levels).Tooltip(strings.Join(labels, " / "))
				}
				if passives := passiveLabels(catalog, character.PassiveReferences); len(passives) > 0 {
					appendDetail("✓ " + strings.Join(passives, ", ")).Tooltip(t["active_passives"])
				}
			})
		})
		ui.Button(t["game_state"]).Label(t["game_state"] + " · " + character.Name).OnClick(func() { actions.state(id) })
		buildLabel := t["create_build"]
		if character.Build != nil {
			buildLabel = t["view_build"]
		}
		ui.Button(buildLabel).Label(buildLabel + " · " + character.Name).OnClick(func() { actions.build(id) })
	})
}

func reorderCharacters(characters []app.WorkspaceCharacter, source, target int) []app.WorkspaceCharacter {
	from := slices.IndexFunc(characters, func(c app.WorkspaceCharacter) bool { return c.CharacterID == source })
	to := slices.IndexFunc(characters, func(c app.WorkspaceCharacter) bool { return c.CharacterID == target })
	if from < 0 || to < 0 || from == to {
		return nil
	}
	out := slices.Clone(characters)
	moved := out[from]
	out = slices.Insert(slices.Delete(out, from, from+1), to, moved)
	for i := range out {
		out[i].Priority = i + 1
	}
	return out
}
