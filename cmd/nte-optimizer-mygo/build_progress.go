package main

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/optimizer"
)

func buildProgress(progress *ui.Signal[optimizer.SearchProgress], text map[string]string, printer *message.Printer) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Hex("#202632"))).Children(func() {
		ui.Text(text["search_best_build"]).Style(s.FontWeight(s.Bold))
		ui.Text(func() string {
			update := progress.Get()
			rate := float64(update.Visited) / max(float64(update.ElapsedMS)/1000, .001)
			return strings.NewReplacer(
				"{workers}", printer.Sprintf("%d", max(1, update.Workers)),
				"{candidates}", printer.Sprintf("%d", update.Candidates),
				"{rate}", printer.Sprintf("%.0f", math.Round(rate)),
				"{pruned}", printer.Sprintf("%d", update.Pruned),
			).Replace(text["workers_candidates"])
		}).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(func() string {
			update := progress.Get()
			key := "tested_progress_short"
			if update.Total > 0 {
				key = "tested_progress"
			}
			label := strings.NewReplacer(
				"{visited}", printer.Sprintf("%d", update.Visited),
				"{total}", printer.Sprintf("%d", update.Total),
				"{elapsed}", printer.Sprintf("%.1f", float64(update.ElapsedMS)/1000),
			).Replace(text[key])
			if update.Total > update.Visited && update.Pruned == 0 {
				rate := float64(update.Visited) / max(float64(update.ElapsedMS)/1000, .001)
				seconds := float64(update.Total-update.Visited) / max(1, rate)
				eta := printer.Sprintf("%.0f", math.Ceil(seconds)) + " " + text["second_short"]
				switch {
				case seconds >= 3600:
					eta = printer.Sprintf("%.1f", seconds/3600) + " " + text["hour_short"]
				case seconds >= 60:
					eta = printer.Sprintf("%.0f", math.Ceil(seconds/60)) + " " + text["minute_short"]
				}
				label += " · " + strings.ReplaceAll(text["no_cuts_eta"], "{eta}", eta)
			}
			return label
		}).Role(ui.RoleStatus)
		ui.ProgressBar(func() float64 {
			update := progress.Get()
			if update.Finished {
				return 1
			}
			if update.Total == 0 {
				return -1
			}
			return min(1, float64(update.Visited)/float64(update.Total))
		}).Label(text["search_best_build"]).Style(s.Width(s.Fill))
	})
}
