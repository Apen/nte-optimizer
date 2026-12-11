package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/desktopreport"
)

func optimizationLogButton(report desktopreport.Log, t map[string]string, lang string) {
	open := ui.NewSignal(false)
	window := ui.Current()
	ui.Button(t["calculation_log"]).OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		copied := ui.NewSignal(false)
		active := true
		var reset func()
		ui.OnCleanup(func() {
			active = false
			if reset != nil {
				reset()
			}
		})
		panel.Label(t["last_calculation_log"]).Style(s.Width(700), s.Height(460), s.Padding(18), s.Gap(10))
		panel.Children(func() {
			ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(t["diagnostic"]).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(t["last_calculation_log"]).Style(s.FontSize(20), s.FontWeight(s.Bold))
				})
				ui.Button(func() string {
					if copied.Get() {
						return t["copied"]
					}
					return t["copy"]
				}).OnClick(func() {
					labels := []string{t["start"] + ": " + report.StartedAt, t["end"] + ": " + firstLabel(report.FinishedAt, "—"), t["status"] + ": " + report.Status}
					for _, row := range report.Entries {
						labels = append(labels, "["+row.Level+"] ["+row.Stage+"] "+row.Message)
					}
					window.WriteClipboardThen(strings.Join(labels, "\n"), func(err error) {
						if err == nil && active {
							copied.Set(true)
							if reset != nil {
								reset()
							}
							reset = window.After(1500*time.Millisecond, func() { copied.Set(false) })
						}
					})
				})
			})
			status := t["in_progress"]
			if report.Status == "success" {
				status = t["completed"]
			} else if report.Status == "error" {
				status = t["error"]
			}
			started, _ := time.Parse(time.RFC3339, report.StartedAt)
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(status).Style(s.FontWeight(s.Bold))
				ui.Text(localizedDateTime(t, started, lang)).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, entry := range report.Entries {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8), s.Padding(5)).Children(func() {
							levelColor := s.Palette.TextMuted
							if entry.Level == "ERROR" {
								levelColor = s.Hex("#fca5a5")
							}
							ui.Text(entry.Level).Style(s.Width(52), s.TextColor(levelColor))
							ui.Text(entry.Stage).Style(s.Width(112), s.FontWeight(s.Bold))
							message := entry.Message
							if entry.Code == desktopreport.OptimalityUnconfirmed {
								message = t["optimality_unconfirmed"]
							}
							ui.Text(message).Style(s.Grow(1), s.MinWidth(0))
						})
					}
				})
			})
			ui.Button(t["mygo_close"]).OnClick(func() { open.Set(false) })
		})
	})
}
