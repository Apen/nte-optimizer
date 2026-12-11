package main

import (
	"cmp"
	"context"
	"log"
	"maps"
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
	"nte-optimizer/internal/desktopreport"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
)

func (p prototype) optimizerWithReservations(characterID int) (app.OptimizerService, error) {
	service := p.service
	var err error
	service.ReservedModuleIDs, service.ReservedCartridgeIDs, service.ReservedArcIDs, err = app.HigherPriorityReservationsWithArcs(p.workspace, characterID)
	return service, err
}

type buildSearchOptions struct {
	experimental, simulate, excludeEquipped *ui.Signal[bool]
}

func newBuildSearchOptions() *buildSearchOptions {
	return &buildSearchOptions{ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)}
}

type buildSession struct {
	characterID          int
	profileID            string
	rules                *ui.Signal[map[string]moduleRule]
	result               *ui.Signal[*outcome]
	report               *ui.Signal[*desktopreport.Log]
	failure              *ui.Signal[string]
	running, stopPending *ui.Signal[bool]
	progress             *ui.Signal[optimizer.SearchProgress]
	stop                 context.CancelFunc
	searchID             uint64
}

func newBuildSession() *buildSession {
	return &buildSession{
		rules:   ui.NewSignalFunc(map[string]moduleRule{}, nil),
		result:  ui.NewSignal[*outcome](nil),
		report:  ui.NewSignal[*desktopreport.Log](nil),
		failure: ui.NewSignal(""),
		running: ui.NewSignal(false), stopPending: ui.NewSignal(false),
		progress: ui.NewSignal(optimizer.SearchProgress{}),
	}
}

func (b *buildSession) selectCharacter(id int) {
	b.characterID = id
	b.profileID = ""
	b.rules.Set(map[string]moduleRule{})
	b.clearResult()
}

func (b *buildSession) clearResult() {
	b.searchID++
	if b.stop != nil {
		b.stop()
		b.stop = nil
	}
	b.running.Set(false)
	b.stopPending.Set(false)
	b.result.Set(nil)
	b.report.Set(nil)
	b.failure.Set("")
}

func (p prototype) optimizerView(characterID int, onSaved func()) {
	t := p.catalog.UI
	workspace, err := app.LoadBuildWorkspace(p.workspace, p.service.DataDir, p.lang)
	if err != nil {
		log.Print(err)
		ui.Text(t["error"])
		return
	}
	profiles := p.profiles
	if characterID != 0 {
		profiles = nil
		for _, profile := range p.profiles {
			if profile.CharacterID == characterID {
				profiles = append(profiles, profile)
			}
		}
	}
	if len(profiles) == 0 {
		ui.Text(t["no_profile"])
		return
	}
	choices := make([]selectOption, len(profiles))
	for i, profile := range profiles {
		choices[i] = selectOption{profile.ID, profile.Name}
	}
	profileNames := make(map[string]string, len(choices))
	for _, choice := range choices {
		profileNames[choice.id] = choice.label
	}
	session := p.buildSession
	if session == nil {
		session = newBuildSession()
	}
	initial := slices.IndexFunc(profiles, func(profile app.ProfileSummary) bool {
		return profile.CharacterID == session.characterID && profile.ID == session.profileID
	})
	var savedResult *app.OptimizationResult
	if initial < 0 {
		initial = 0
	}
	if session.profileID == "" && slices.ContainsFunc(workspace.Characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == characterID && item.Build != nil }) {
		value, err := app.SavedOptimizationResult(p.workspace, characterID)
		if err != nil {
			log.Print(err)
		}
		if value != nil {
			if i := slices.IndexFunc(profiles, func(profile app.ProfileSummary) bool { return profile.ID == value.ProfileID }); i >= 0 {
				initial = i
				savedResult = value
			}
		}
	}
	selected := ui.NewSignal(profiles[initial].ID)
	options := p.searchOptions
	if options == nil {
		options = newBuildSearchOptions()
	}
	running := session.running
	gear, err := app.LoadEquipmentCatalog(p.workspace, p.service.DataDir, p.lang)
	if err != nil {
		log.Print(err)
		ui.Text(t["error"])
		return
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20, 36), s.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				id := selected.Get()
				i := slices.IndexFunc(profiles, func(profile app.ProfileSummary) bool { return profile.ID == id })
				if i < 0 {
					return
				}
				if profiles[i].CharacterID != session.characterID {
					session.selectCharacter(profiles[i].CharacterID)
				}
				if id != session.profileID {
					session.profileID = id
					session.clearResult()
					if savedResult != nil {
						session.result.Set(&outcome{result: *savedResult})
						savedResult = nil
					}
				}
				p.profileBuilder(profiles[i], gear, workspace.Characters, options, running, session, onSaved, func() {
					optionSelect(ui.SelectBase(selected), func() []selectOption { return choices }, t["profile"], func() string {
						return profileNames[selected.Get()]
					}, func(id string) bool { return selected.Get() == id }).Disabled(running)
				})
			})
		})
	})
}

func (p prototype) profileBuilder(profile app.ProfileSummary, gear app.EquipmentCatalog, characters []app.WorkspaceCharacter, options *buildSearchOptions, running *ui.Signal[bool], session *buildSession, onSaved func(), profileSelect func()) {
	t := p.catalog.UI
	printer := message.NewPrinter(language.Make(p.lang))
	targetData, err := p.service.Target(profile.ID)
	if err != nil {
		log.Print(err)
		ui.Text(t["error"])
		return
	}
	saved, err := app.LoadStrategyOverrides(p.workspace)
	if err != nil {
		log.Print(err)
		ui.Text(t["error"])
		return
	}
	var initial *app.WeightOverrides
	if value, ok := saved.Profiles[profile.ID]; ok {
		initial = &value
	}
	version := ui.NewSignal(0)
	status := ui.NewSignal("")
	progress, stopPending := session.progress, session.stopPending
	result, calculationLog, rules := session.result, session.report, session.rules
	settingsOpen := ui.NewSignal(result.Peek() == nil)
	watchStrategyInput(result, func(value *outcome) {
		if value != nil {
			settingsOpen.Set(false)
		}
	})
	watchStrategyInput(session.failure, func(value string) {
		if value != "" {
			settingsOpen.Set(true)
		}
	})
	toggle := func(id string, rule moduleRule) {
		next := maps.Clone(rules.Peek())
		if next[id] == rule {
			delete(next, id)
		} else {
			next[id] = rule
		}
		rules.Set(next)
	}
	window := ui.Current()
	ui.Dynamic(func() {
		current := version.Get()
		stored := initial
		if current != 0 {
			stored = nil
		}
		draft := makeStrategyDraft(profile, targetData, stored, gear, p.catalog)
		draft.settings.TeamAllies = slices.DeleteFunc(draft.settings.TeamAllies, func(ally app.TeamAlly) bool {
			return ally.CharacterID == profile.CharacterID || !slices.ContainsFunc(characters, func(character app.WorkspaceCharacter) bool {
				return character.CharacterID == ally.CharacterID
			})
		})
		var arcs []selectOption
		arcOptions := ui.NewSignalFunc([]selectOption(nil), slices.Equal[[]selectOption])
		arcChoiceSignal := ui.NewSignal("")
		showArcOptions := func(progression *app.Progression) {
			choices := slices.Clone(arcs)
			index := slices.IndexFunc(arcs, func(option selectOption) bool { return option.id == draft.settings.ArcForkID })
			if index >= 0 && progression != nil {
				fork := arcs[index].id
				if i := slices.IndexFunc(gear.Arcs, func(arc app.EquipmentCatalogArc) bool { return arc.ForkID == fork }); i >= 0 {
					choices[index].label = arcOptionLabel(t, gear.Arcs[i], progression.Level)
				}
			}
			arcOptions.Set(choices)
		}
		updateArcOptions := func() {
			arcs = buildArcOptions(profile.CharacterID, characters, gear.Arcs, draft.settings.TeamAllies, p.catalog)
			if !slices.ContainsFunc(arcs, func(option selectOption) bool { return option.id == draft.settings.ArcForkID }) {
				draft.settings.ArcForkID = ""
			}
			if len(arcs) == 1 {
				draft.settings.ArcForkID = app.NoArcForkSelection
			}
			arcChoiceSignal.Set(draft.settings.ArcForkID)
			showArcOptions(nil)
		}
		updateArcOptions()
		mainStatsReady := ui.NewSignal(len(draft.settings.MainStats) > 0)
		defaultMode := t["search_fast"]
		if options.experimental.Peek() {
			defaultMode = t["search_beta"]
		}
		mode := ui.NewSignal(defaultMode)
		var pending func()
		dirty := false
		disposed := false
		var characterProgression, arcProgression *app.Progression
		characterProgressionValid, arcProgressionValid := ui.NewSignal(true), ui.NewSignal(true)
		confirmed := map[app.ArcConditionKey]int{}
		teamPreview := ui.NewSignal[*app.TeamPreview](nil)
		previewFailed := ui.NewSignal(false)
		previewTicket := 0
		refreshPreview := func() {
			previewTicket++
			ticket := previewTicket
			previewFailed.Set(false)
			clear(confirmed)
			arcProgression = nil
			arcProgressionValid.Set(true)
			if teamPreview.Peek() != nil {
				teamPreview.Set(nil)
			}
			showArcOptions(nil)
			fork := draft.settings.ArcForkID
			if fork == "" {
				return
			}
			allies := slices.Clone(draft.settings.TeamAllies)
			if len(allies) == 0 && fork == app.NoArcForkSelection {
				return
			}
			p.workers.Add(1)
			go func() {
				defer p.workers.Done()
				service, err := p.optimizerWithReservations(profile.CharacterID)
				var value app.TeamPreview
				if err == nil {
					value, err = service.PreviewTeam(p.workspace, profile.ID, p.lang, fork, allies)
				}
				if err != nil {
					log.Print(err)
				}
				window.Post(func() {
					if !disposed && ticket == previewTicket {
						previewFailed.Set(err != nil)
						if err == nil {
							showArcOptions(value.ActiveArcProgression)
							teamPreview.Set(&value)
						}

					}
				})
			}()
		}
		persist := func(show bool) bool {
			if pending != nil {
				pending()
				pending = nil
			}
			if !mainStatsReady.Peek() {
				return false
			}
			settings, _ := draft.request()
			if _, err := app.SaveProfileSettings(p.workspace, profile.ID, settings); err != nil {
				log.Print(err)
				if show {
					status.Set(strings.ReplaceAll(t["profile_save_failed"], "{name}", profile.Name))
				}
				return false
			}
			dirty = false
			if show {
				status.Set(strings.ReplaceAll(t["profile_saved"], "{name}", profile.Name))
			}
			return true
		}
		changed := func() {
			mainStatsReady.Set(len(draft.settings.MainStats) > 0)
			result.Set(nil)
			dirty = true
			if pending != nil {
				pending()
			}
			pending = window.After(350*time.Millisecond, func() {
				if dirty {
					persist(true)
				}
			})
		}
		reset := func() {
			if pending != nil {
				pending()
				pending = nil
			}
			if err := app.DeleteProfileStrategy(p.workspace, profile.ID); err != nil {
				log.Print(err)
				status.Set(t["error"])
				return
			}
			dirty = false
			result.Set(nil)
			version.Update(func(value int) int { return value + 1 })
		}
		ui.OnCleanup(func() {
			disposed = true
			if dirty {
				persist(false)
			}
		})
		watchStrategyInput(arcChoiceSignal, func(value string) {
			if value == draft.settings.ArcForkID {
				return
			}
			draft.settings.ArcForkID = value
			refreshPreview()
			changed()
		})
		watchStrategyInput(mode, func(value string) {
			options.experimental.Set(value == t["search_beta"])
			result.Set(nil)
		})
		watchStrategyInput(options.simulate, func(bool) { result.Set(nil) })
		watchStrategyInput(options.excludeEquipped, func(bool) { result.Set(nil) })
		refreshPreview()
		start := func() {
			if running.Peek() || !mainStatsReady.Peek() || !characterProgressionValid.Peek() || !arcProgressionValid.Peek() {
				return
			}
			if !persist(false) {
				status.Set(strings.ReplaceAll(t["profile_save_failed"], "{name}", profile.Name))
				return
			}
			settings, tunings := draft.request()
			settings.SimulateCartridgeMainStats = true
			settings.SimulateModuleStats = options.simulate.Peek()
			settings.ExcludeEquipped = options.excludeEquipped.Peek()
			if characterProgression != nil || arcProgression != nil {
				settings.Progression = &app.ProgressionSimulation{Character: characterProgression, Arc: arcProgression}
			}
			if preview := teamPreview.Peek(); preview != nil {
				for _, option := range preview.ArcConditions {
					if stacks := confirmed[option.ArcConditionKey]; stacks > 0 {
						settings.ArcConditions = append(settings.ArcConditions, app.ArcConditionSelection{ArcConditionKey: option.ArcConditionKey, Stacks: stacks})
					}
				}
			}
			moduleRules := maps.Clone(rules.Peek())
			searchMode := "fast"
			if mode.Peek() == t["search_beta"] {
				searchMode = "beta"
			}
			var pinned, excluded []string
			for id, rule := range moduleRules {
				if rule == modulePinned {
					pinned = append(pinned, id)
				}
				if rule == moduleExcluded {
					excluded = append(excluded, id)
				}
			}
			report := desktopreport.Begin(profile.ID, searchMode, tunings, pinned, excluded, &settings)
			session.clearResult()
			ctx, cancel := context.WithCancel(p.ctx)
			session.stop = cancel
			searchID := session.searchID
			running.Set(true)
			status.Set("")
			progress.Set(optimizer.SearchProgress{})
			p.workers.Add(1)
			go func() {
				defer p.workers.Done()
				defer cancel()
				started := time.Now()
				service, err := p.optimizerWithReservations(profile.CharacterID)
				service.WeightOverrides = &settings
				service.PinnedModuleIDs = map[string]bool{}
				service.ExcludedModuleIDs = map[string]bool{}
				for id, rule := range moduleRules {
					if rule == modulePinned {
						service.PinnedModuleIDs[id] = true
					}
					if rule == moduleExcluded {
						service.ExcludedModuleIDs[id] = true
					}
				}
				var last time.Time
				var lastProgress optimizer.SearchProgress
				observeProgress := service.Progress
				service.Progress = func(update optimizer.SearchProgress) {
					lastProgress = update
					if observeProgress != nil {
						observeProgress(update)
					}
					if !update.Finished && time.Since(last) < 100*time.Millisecond {
						return
					}
					last = time.Now()
					window.Post(func() {
						if searchID == session.searchID {
							progress.Set(update)
						}
					})
				}

				var value app.OptimizationResult
				if err == nil {
					value, err = service.OptimizeFlexibleProjectWithArc(ctx, p.workspace, profile.ID, true, p.lang, searchMode, tunings, settings.ArcForkID)
				}
				elapsed := time.Since(started)
				report.Finish(value, lastProgress, apperrors.ForClient(err))
				canceled := ctx.Err() != nil
				if err != nil && !canceled {
					log.Print(err)
				}
				window.Post(func() {
					if searchID != session.searchID {
						return
					}
					session.stop = nil
					running.Set(false)
					stopPending.Set(false)
					calculationLog.Set(&report)
					switch {
					case err == nil:
						status.Set("")
						result.Set(&outcome{value, elapsed})
					case canceled:
						status.Set(t["error_cancelled"])
					default:
						session.failure.Set(applicationErrorLabel(t, err))
					}
				})
			}()
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
			disclosure := ui.CollapsibleBase(settingsOpen)
			contextName := t["nav_characters"]
			if i := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == profile.CharacterID }); i >= 0 {
				contextName = characters[i].Name
			}
			disclosure.Trigger.Label(t["configuration"]).Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(t["configuration"]).Style(s.FontWeight(s.Bold))
					ui.Text(func() string { return contextName + " · " + profile.Name + " · " + mode.Get() }).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(func() string {
					if settingsOpen.Get() {
						return t["collapse_settings"] + "  ⌃"
					}
					return t["edit_settings"] + "  ⌄"
				}).Style(s.Padding(6), s.Radius(6), s.Background(s.Palette.Surface))
			})
			disclosure.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill), s.Padding(12), s.Gap(9), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Align(s.End)).Children(func() {
						p.gameImage(assetFile("characters", strconv.Itoa(profile.CharacterID)), profile.Name, 52, 52, false)
						ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(180), s.Gap(4)).Children(func() { ui.Text(t["profile"]).Style(s.FontSize(12)); profileSelect() })
						ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(180), s.Gap(4)).Children(func() {
							ui.Text(t["arc"]).Style(s.FontSize(12))
							optionSelect(ui.SelectBase(arcChoiceSignal), arcOptions.Peek, t["arc"], func() string {
								selected := arcChoiceSignal.Get()
								for _, option := range arcOptions.Get() {
									if option.id == selected {
										return option.label
									}
								}
								return t["select_arc"]
							}, func(id string) bool { return arcChoiceSignal.Get() == id }).Disabled(running)
						})
						ui.Column().Style(s.Width(0), s.Grow(0.8), s.MinWidth(140), s.Gap(4)).Children(func() {
							ui.Text(t["search_method"]).Style(s.FontSize(12))
							ui.Select(mode, []string{t["search_fast"], t["search_beta"]}).Label(t["search_method"]).Disabled(running).Style(s.Width(s.Fill))
						})
						ui.PrimaryButton(t["find_best_build"]).Style(s.Padding(10, 16)).Disabled(func() bool {
							return running.Get() || !mainStatsReady.Get() || arcChoiceSignal.Get() == "" || !characterProgressionValid.Get() || !arcProgressionValid.Get()
						}).OnClick(start)
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Align(s.Start)).Children(func() {
						if active := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == profile.CharacterID }); active >= 0 {
							character := characters[active]
							ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(215)).Children(func() {
								progressionInputs(t["character_progression"], app.Progression{Level: character.Level, Breakthrough: character.BreakthroughLevel}, characterProgression, t, running, func(value *app.Progression, valid bool) {
									characterProgression = value
									characterProgressionValid.Set(valid)
									result.Set(nil)
								})
							})
						}
						ui.Dynamic(func() {
							if info := teamPreview.Get(); info != nil && info.ActiveArcProgression != nil {
								ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(215)).Children(func() {
									progressionInputs(t["arc_progression"], *info.ActiveArcProgression, arcProgression, t, running, func(value *app.Progression, valid bool) {
										arcProgression = value
										arcProgressionValid.Set(valid)
										result.Set(nil)
									})
								})
							}
						})
					})
					ui.Checkbox(options.simulate, t["simulate_module_stats"]).Disabled(running)
					p.teamSetup(profile.CharacterID, characters, gear.Arcs, draft.settings.TeamAllies, running, func(allies []app.TeamAlly) {
						draft.settings.TeamAllies = slices.Clone(allies)
						updateArcOptions()
						refreshPreview()
						changed()
					}, func() {
						ui.Dynamic(func() {
							if previewFailed.Get() {
								ui.Text(t["team_preview_failed"]).Role(ui.RoleStatus).Style(s.TextColor(s.Palette.TextMuted))
							}
							if info := teamPreview.Get(); info != nil {
								arcConditionInputs(info.ArcConditions, characters, confirmed, t, running, func(key app.ArcConditionKey, stacks int) { confirmed[key] = stacks; result.Set(nil) })
							}
						})
					})
					strategyEditor(&draft, p.catalog, running, options.excludeEquipped, changed, reset)
				})
			})
		})
		ui.Show(running, func() {
			ui.Button(func() string {
				if stopPending.Get() {
					return t["stop_loading"]
				}
				return t["stop_and_keep"]
			}).Disabled(stopPending).OnClick(func() {
				stopPending.Set(true)
				if session.stop != nil {
					session.stop()
				}
			})
		})
		ui.Show(func() bool { return status.Get() != "" }, func() { ui.Text(status) })
		ui.Dynamic(func() {
			failure, report := session.failure.Get(), calculationLog.Get()
			if failure != "" {
				ui.Column().Role(ui.RoleAlert).Label(t["optimization_failed"]).Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(8), s.Background(s.Hex("#361f2b"))).Children(func() {
					ui.Text(t["optimization_failed"]).Style(s.FontWeight(s.Bold))
					ui.Text(failure)
					if report != nil {
						optimizationLogButton(*report, t, p.lang)
					}
				})
			} else if report != nil && result.Get() == nil {
				optimizationLogButton(*report, t, p.lang)
			}
		})
		ui.Show(running, func() { buildProgress(progress, t, printer) })
	})
	ui.Dynamic(func() {
		current := rules.Get()
		if len(current) == 0 {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text(t["piece_constraints"]).Style(s.FontWeight(s.Bold))
				ui.Text(t["constraints_next_calculation"]).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.Button(t["clear_all"]).Disabled(running).OnClick(func() { rules.Set(map[string]moduleRule{}) })
		})
		for _, rule := range []moduleRule{modulePinned, moduleExcluded} {
			ids := []string{}
			for id, value := range current {
				if value == rule {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				continue
			}
			slices.Sort(ids)
			label, color := t["locked_state"], s.Hex("#a7f3d0")
			if rule == moduleExcluded {
				label, color = t["excluded_state"], s.Hex("#fecaca")
			}
			ui.Row().Style(s.Gap(7), s.Wrap(true)).Children(func() {
				for _, id := range ids {
					name := id
					if index := slices.IndexFunc(gear.Modules, func(item nte.Module) bool { return item.LocalID == id }); index >= 0 {
						item := gear.Modules[index]
						name = firstLabel(item.SetName, p.catalog.Geometries[item.Geometry], item.Geometry, id)
					}
					caption := label + " · " + name
					ui.Button(caption + " ×").Label(t["remove_constraint"] + " · " + caption).
						Tooltip(t["remove_constraint"]).Style(s.TextColor(color)).Disabled(running).
						OnClick(func() { toggle(id, rule) })
				}
			})
		}
	})
	ui.Dynamic(func() {
		if value := result.Get(); value != nil {
			settings, err := app.LoadStrategyOverrides(p.workspace)
			if err != nil {
				log.Print(err)
			}
			var persisted *app.WeightOverrides
			if stored, ok := settings.Profiles[profile.ID]; ok {
				persisted = &stored
			}
			strategy := makeStrategyDraft(profile, targetData, persisted, gear, p.catalog)
			rankingStats := make([]string, 0, len(strategy.goals)+len(strategy.settings.MainStats))
			for _, id := range strategy.goals {
				if !strategy.settings.Goals[id].Disabled {
					rankingStats = append(rankingStats, id)
				}
			}
			rankingStats = append(rankingStats, strategy.settings.MainStats...)
			actions := buildResultActions{
				report:      session.report.Get(),
				profileName: profile.Name, rankingStats: rankingStats, characters: characters, rules: rules, toggle: toggle,
				refreshCharacters: func() ([]app.WorkspaceCharacter, error) {
					updated, err := app.LoadBuildWorkspace(p.workspace, p.service.DataDir, p.lang)
					return updated.Characters, err
				},
				save: func(result app.OptimizationResult) error {
					_, err := app.SaveOptimizationResult(p.workspace, result)
					if err == nil && onSaved != nil {
						onSaved()
					}
					return err
				},
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() { p.results(*value, printer, actions) })
		}
	})
}

func buildArcOptions(characterID int, characters []app.WorkspaceCharacter, arcs []app.EquipmentCatalogArc, allies []app.TeamAlly, catalog locale.PresentationCatalog) []selectOption {
	teamArcs := make(map[string]bool, len(allies))
	for _, ally := range allies {
		for _, character := range characters {
			if character.CharacterID == ally.CharacterID && character.TeamGear.ArcID != "" {
				teamArcs[character.TeamGear.ArcID] = true
			}
		}
	}
	byFork := make(map[string]app.EquipmentCatalogArc)
	for _, arc := range arcs {
		compatible := arc.EquippedCharacterID == characterID || slices.ContainsFunc(arc.CompatibleCharacters, func(candidate app.ArcCompatibleCharacter) bool { return candidate.CharacterID == characterID })
		if !compatible || teamArcs[arc.ID.Key()] {
			continue
		}
		current, found := byFork[arc.ForkID]
		if !found || cmp.Or(cmp.Compare(arc.Level, current.Level), cmp.Compare(arc.Star, current.Star), cmp.Compare(arc.Breakthrough, current.Breakthrough), strings.Compare(current.ID.Key(), arc.ID.Key())) > 0 {
			byFork[arc.ForkID] = arc
		}
	}
	choices := slices.Collect(maps.Values(byFork))
	sorter := collate.New(language.Make(catalog.Locale))
	slices.SortFunc(choices, func(a, b app.EquipmentCatalogArc) int {
		return cmp.Or(cmp.Compare(b.Level, a.Level), sorter.CompareString(firstLabel(a.Name, a.ForkID), firstLabel(b.Name, b.ForkID)), strings.Compare(a.ForkID, b.ForkID))
	})
	options := make([]selectOption, 0, len(choices)+1)
	for _, arc := range choices {
		options = append(options, selectOption{arc.ForkID, arcOptionLabel(catalog.UI, arc, arc.Level)})
	}
	return append(options, selectOption{app.NoArcForkSelection, catalog.UI["no_arc"]})
}

func arcOptionLabel(labels map[string]string, arc app.EquipmentCatalogArc, level int) string {
	return firstLabel(arc.Name, arc.ForkID) + " · " + labels["level"] + " " + strconv.Itoa(level)
}
