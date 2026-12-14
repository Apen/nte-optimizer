package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/desktopscan"
	"nte-optimizer/internal/scanlog"
	"nte-optimizer/internal/scannerlauncher"
)

const defaultScanDuration = "35 s"

type importModel struct {
	captureDirectory    string
	duration            *ui.Signal[string]
	retain, diagnostics *ui.Signal[bool]
	summary             *ui.Signal[*app.AccountImportSummary]
	busy, recovering    *ui.Signal[bool]
	status, failure     *ui.Signal[string]
	events              *ui.Signal[[]scanlog.Event]
	start               func(scannerlauncher.Options)
	refresh             func()
}

func newImportModel(summary app.AccountImportSummary) *importModel {
	return &importModel{
		duration: ui.NewSignal(defaultScanDuration), retain: ui.NewSignal(false), diagnostics: ui.NewSignal(false),
		summary: ui.NewSignal(&summary), busy: ui.NewSignal(false), recovering: ui.NewSignal(false),
		status: ui.NewSignal(""), failure: ui.NewSignal(""), events: ui.NewSignalFunc([]scanlog.Event(nil), nil),
	}
}

func (p prototype) accountImport(language func() string, onImported func(), run func(context.Context, string, string, string, string, scannerlauncher.Options) (app.AccountImportSummary, error)) *importModel {
	summary, err := app.LoadAccountImportSummary(p.workspace)
	if err != nil {
		log.Print(err)
	}
	model := newImportModel(summary)
	model.captureDirectory = filepath.Join(filepath.Dir(scannerlauncher.OutputDir(p.workspace)), "diagnostic-captures")
	window := ui.Current()
	model.refresh = func() {
		events, err := scanlog.Read(scanlog.Path(p.workspace))
		if err != nil {
			log.Print(err)
			return
		}
		model.events.Set(events)
	}
	model.start = func(opts scannerlauncher.Options) {
		if model.busy.Peek() {
			return
		}
		model.busy.Set(true)
		model.recovering.Set(opts.StopPktmonFirst)
		model.failure.Set("")
		model.status.Set("")
		if !opts.StopPktmonFirst {
			model.events.Set(nil)
			model.status.Set("scan_waiting")
		}
		lang := language()
		p.workers.Add(1)
		go func() {
			defer p.workers.Done()
			summary, err := run(p.ctx, filepath.Dir(p.service.DataDir), p.workspace, p.service.DataDir, lang, opts)
			if err != nil {
				log.Print(err)
			}
			window.Post(func() {
				model.busy.Set(false)
				model.recovering.Set(false)
				model.refresh()
				if err != nil {
					model.status.Set("")
					model.failure.Set(scanErrorKey(err, opts.StopPktmonFirst))
					return
				}
				model.summary.Set(&summary)
				onImported()

				model.status.Set("scan_finished")
			})
		}()
	}
	return model
}

func scanErrorKey(err error, recovering bool) string {
	var classified *apperrors.Error
	if errors.As(desktopscan.ClassifyError(err), &classified) {
		switch classified.Code {
		case "scan_busy":
			return "scan_error_busy"
		case "scan_diagnostic_unavailable":
			return "scan_error_diagnostic_unavailable"
		case "scan_failed":
			return "scan_error_generic"
		}
	}
	if recovering {
		return "scan_recovery_failed"
	}
	return "scan_error_generic"
}

func canRecoverScan(events []scanlog.Event) bool {
	needed := false
	for _, event := range events {
		switch {
		case event.Stage == "pktmon_recovery" && event.Status == "complete":
			needed = false
		case event.Stage == "pktmon_recovery" && event.Status == "requested":
			needed = true
		case event.Stage == "pktmon_status" && (event.Status == "failed" || event.Status == "already_running"):
			needed = true
		default:
			switch event.Code {
			case "pktmon_status_unknown", "pktmon_status_failed", "pktmon_already_running", "pktmon_stop_failed", "pktmon_permission_denied":
				needed = true
			}
		}
	}
	return needed
}

func importView(model *importModel, t map[string]string, lang string) {
	window := ui.Current()
	if model.refresh != nil {
		var cancel func()
		var tick func()
		tick = func() {
			model.refresh()
			cancel = window.After(time.Second, tick)
		}
		cancel = window.After(0, tick)
		ui.OnCleanup(func() { cancel() })
	}
	duration, retain, diagnostics := model.duration, model.retain, model.diagnostics
	journalOpen := ui.NewSignal(model.failure.Peek() != "")
	watchStrategyInput(model.failure, func(failure string) {
		if failure != "" {
			journalOpen.Set(true)
		}
	})
	watchStrategyInput(model.status, func(status string) {
		if status == "scan_finished" {
			journalOpen.Set(false)
		}
	})
	scanStep := ui.NewMemo(func() int {
		if !model.busy.Get() {
			return -1
		}
		events := model.events.Get()
		for i := len(events) - 1; i >= 0; i-- {
			event := events[i]
			if event.Stage == "capture" && event.Status == "ready" {
				return 2
			}
			if event.Stage == "capture" && event.Status == "window_complete" {
				return 3
			}
		}
		return 1
	})
	start := func(recover bool) {
		seconds, _ := strconv.Atoi(strings.TrimSuffix(duration.Peek(), " s"))
		model.start(scannerlauncher.Options{Seconds: seconds, RetainCapture: retain.Peek(), StopPktmonFirst: recover})
	}
	card := s.Of(s.Width(s.Fill), s.Padding(15), s.Gap(9), s.Radius(8), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	viewport := window.Size()
	wide := ui.NewMemo(func() bool { return viewport.Get().Width >= 1280 })
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 36), s.Gap(18)).Children(func() {
			ui.Text(t["import_section"]).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Text(t["update_game_data"]).Style(s.FontSize(42), s.FontWeight(s.Bold))
			ui.Text(t["import_description"]).Style(s.MaxWidth(660), s.TextColor(s.Palette.TextMuted))
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Box().Style(s.Width(s.Fill), s.Gap(16), s.Dynamic(func() s.Attr {
				if wide.Get() {
					return s.Direction(s.Horizontal)
				}
				return s.Direction(s.Vertical)
			})).Children(func() {
				ui.Column().Style(s.Gap(16), s.Dynamic(func() s.Attr {
					if wide.Get() {
						return s.Of(s.Width(0), s.Grow(1))
					}
					return s.Width(s.Fill)
				})).Children(func() {
					ui.Column().Style(card).Children(func() {
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							if icon, err := navigationIcon("import"); err == nil {
								ui.Box().Style(s.Width(42), s.Height(42), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#36182b"))).Children(func() {
									ui.Icon(icon).Style(s.Width(19), s.Height(19), s.TextColor(s.Hex("#f9a8d4")))
								})
							}
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(t["scan_title"]).Style(s.FontSize(18), s.FontWeight(s.Bold))
								ui.Text(t["scan_description"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							})
						})
						ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8), s.Radius(8), s.Background(s.Hex("#171b24")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
							for i, key := range []string{"scan_step_ready", "scan_step_admin", "scan_step_login", "scan_step_import"} {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(7), s.Padding(4, 6), s.Radius(5), s.Dynamic(func() s.Attr {
									if scanStep.Get() == i {
										return s.Background(s.Hex("#48253d"))
									}
									return s.Background(s.Transparent)
								})).Children(func() {
									ui.Text(strconv.Itoa(i+1)+".").Style(s.FontWeight(s.Bold), s.TextColor(s.Hex("#f9a8d4")))
									ui.Text(t[key]).Style(s.Grow(1), s.MinWidth(0))
								})
							}
						})
						ui.Row().Style(s.Gap(10), s.Align(s.End), s.Wrap(true)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								ui.Text(t["scan_duration"]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
								ui.Select(duration, []string{"30 s", defaultScanDuration, "45 s", "60 s", "90 s", "120 s", "180 s"}).
									Label(t["scan_duration"]).Style(s.Width(152)).Disabled(model.busy)
							})
							ui.PrimaryButton(func() string {
								if model.busy.Get() {
									return t["scan_running"]
								}
								return t["scan_start"]
							}).Style(s.Width(228), s.Height(40)).Disabled(model.busy).OnClick(func() { start(false) })
						})
						ui.Text(t["scan_privacy"]).Style(s.TextColor(s.Palette.TextMuted))
						options := sectionDisclosure(diagnostics, t["scan_diagnostics_options"], nil)
						options.Panel(func(panel ui.Element) {
							panel.Style(s.Padding(8, 12), s.Gap(5)).Children(func() {
								ui.Checkbox(retain, t["scan_retain_capture"]).Disabled(model.busy)
								ui.Text(strings.ReplaceAll(t["scan_retain_capture_description_native"], "{directory}", model.captureDirectory)).Style(s.TextColor(s.Palette.TextMuted))
							})
						})
					})
					ui.Show(func() bool { return model.failure.Get() != "" }, func() {
						ui.Text(func() string { return t[model.failure.Get()] }).Role(ui.RoleAlert).Style(s.TextColor(s.Hex("#fca5a5")))
					})
					ui.Show(func() bool { return model.status.Get() != "" }, func() {
						ui.Text(func() string {
							key := model.status.Get()
							if key == "scan_waiting" {
								switch scanStep.Get() {
								case 2:
									return t["scan_login_now"]
								case 3:
									return t["scan_processing"]
								}
							}
							if key != "scan_finished" {
								return t[key]
							}
							summary := model.summary.Get()
							return strings.NewReplacer(
								"{characters}", strconv.Itoa(summary.Characters),
								"{pieces}", strconv.Itoa(summary.Modules+summary.Cartridges),
								"{arcs}", strconv.Itoa(summary.Weapons),
							).Replace(t[key])
						}).Role(ui.RoleStatus).Style(s.TextColor(s.Hex("#6ee7b7")))
					})
					ui.Show(func() bool { return canRecoverScan(model.events.Get()) }, func() {
						ui.Column().Style(card).Children(func() {
							ui.Text(t["scan_recovery_title"]).Style(s.FontWeight(s.Bold))
							ui.Text(t["scan_recovery_warning"])
							ui.Button(func() string {
								if model.recovering.Get() {
									return t["scan_recovery_running"]
								}
								return t["scan_recovery_button"]
							}).Disabled(model.busy).OnClick(func() { start(true) })
						})
					})
					ui.Show(func() bool { return len(model.events.Get()) > 0 }, func() {
						ui.Column().Style(card).Children(func() {
							journal := sectionDisclosure(journalOpen, t["scan_log_title"], nil)
							journal.Panel(func(panel ui.Element) {
								panel.Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
									ui.Button(t["copy"]).OnClick(func() {
										lines := make([]string, 0, len(model.events.Peek()))
										for _, event := range model.events.Peek() {
											lines = append(lines, scanLogLine(t, event, true, lang))
										}
										window.Clipboard().SetText(strings.Join(lines, "\n"))
									})
									ui.Text(t["scan_log_privacy"]).Style(s.TextColor(s.Palette.TextMuted))
									ui.ScrollView().Style(s.MaxHeight(475)).Children(func() {
										ui.Column().Style(s.Width(s.Fill)).Children(func() {
											ui.Dynamic(func() {
												for _, event := range model.events.Get() {
													line := ui.Text(scanLogLine(t, event, false, lang)).Style(s.Width(s.Fill), s.Padding(9, 0), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
													switch event.Status {
													case "partial":
														line.Style(s.TextColor(s.Hex("#fcd34d")))
													case "failed", "incomplete", "already_running":
														line.Style(s.TextColor(s.Hex("#fca5a5")))
													}
												}
											})
										})
									})
								})
							})
						})
					})
				})
				ui.Column().Style(s.Dynamic(func() s.Attr {
					if wide.Get() {
						return s.Of(s.Width(0), s.Grow(0.48))
					}
					return s.Width(s.Fill)
				})).Children(func() {
					ui.Column().Style(card).Children(func() {
						ui.Text(t["latest_import"]).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Dynamic(func() {
							summary := model.summary.Get()
							if !summary.HasImport {
								ui.Text(t["no_account_data"])
								return
							}
							ui.Text(localizedDateTime(t, summary.ImportedAt, lang)).Style(s.FontSize(19), s.FontWeight(s.Bold))
							if !summary.SourceGeneratedAt.IsZero() {
								ui.Text(strings.ReplaceAll(t["export_generated"], "{date}", localizedDateTime(t, summary.SourceGeneratedAt, lang)))
							}
							metrics := []struct {
								key   string
								count int
							}{{"count_characters", summary.Characters}, {"count_modules", summary.Modules}, {"count_cartridges", summary.Cartridges}, {"count_arcs", summary.Weapons}}
							for i := 0; i < len(metrics); i += 2 {
								ui.Row().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
									for _, row := range metrics[i : i+2] {
										ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4), s.Padding(12), s.Radius(8), s.Background(s.Hex("#171b24")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
											ui.Text(strconv.Itoa(row.count)).Style(s.FontSize(19), s.FontWeight(s.Bold))
											ui.Text(t[row.key]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
										})
									}
								})
							}
						})
					})
				})
			})
		})
	})
}

func localizedDateTime(t map[string]string, date time.Time, lang string) string {
	if date.IsZero() {
		return t["unknown_date"]
	}
	if lang == "fr" {
		return date.Local().Format("02/01/2006 15:04")
	}
	return date.Local().Format("01/02/2006 3:04 PM")
}

var scanLogVersion = regexp.MustCompile(`^(dev|unknown|v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)$`)

func scanLogLine(t map[string]string, event scanlog.Event, forCopy bool, lang string) string {
	line := make([]string, 0, 7+len(event.Counts))
	if parsed, err := time.Parse(time.RFC3339, event.Time); err == nil {
		timestamp := event.Time
		if !forCopy {
			if lang == "fr" {
				timestamp = parsed.Local().Format("15:04:05")
			} else {
				timestamp = parsed.Local().Format("3:04:05 PM")
			}
		}
		line = append(line, timestamp)
	}
	for _, label := range []string{t["scan_log_stage_"+event.Stage], t["scan_log_status_"+event.Status]} {
		if label != "" {
			line = append(line, label)
		}
	}
	if label := t["scan_log_code_"+event.Code]; label != "" {
		line = append(line, label)
		if forCopy {
			line = append(line, "["+event.Code+"]")
		}
	}
	if scanLogVersion.MatchString(event.Version) {
		line = append(line, t["scan_log_version"]+" "+event.Version)
	}
	keys := make([]string, 0, len(event.Counts))
	for key := range event.Counts {
		if t["scan_log_count_"+key] != "" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		line = append(line, t["scan_log_count_"+key]+": "+strconv.Itoa(event.Counts[key]))
	}
	return strings.Join(line, " · ")
}
