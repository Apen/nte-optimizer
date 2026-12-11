package main

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

func equipmentColumns(width float32) int {
	switch {
	case width >= 1280:
		return 3
	case width >= 760:
		return 2
	default:
		return 1
	}
}

// Empty slots keep the final row aligned with the full rows above it.
func cardGridRow(columns, count int, render func(int), attrs ...s.Attr) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Stretch)).Style(attrs...).Children(func() {
		for i := range count {
			ui.Column().Style(s.Width(0), s.Grow(1)).Children(func() { render(i) })
		}
		for range columns - count {
			ui.Box().Style(s.Width(0), s.Grow(1))
		}
	})
}
func equipmentCard(label string, content func()) {
	ui.Column().Role(ui.RoleGroup).Label(label).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Radius(9), s.Background(s.Hex("#202632")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip)).Children(content)
}

func equipmentCardHeader(kind string, content func()) {
	background := s.Hex("#202632")
	tinted := true
	switch kind {
	case "modules":
		background = s.Hex("#382016")
	case "cartridges":
		background = s.Hex("#261844")
	case "arcs":
		background = s.Hex("#172e4d")
	default:
		tinted = false
	}
	heading := ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14), s.Align(s.Center), s.Background(background))
	if tinted {
		heading.Style(ui.GradientFill(ui.LinearGradient{From: background, To: s.Hex("#191d27"), Angle: 90}), s.BorderStyle(s.Solid), s.BorderWidth(0, 0, 1, 0), s.BorderColor(background))
	}
	heading.Children(content)
}

func arcCardEffect(label string, render func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(5)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		render()
	})
}

func characterPill(name string, portrait func()) {
	if name == "" {
		return
	}
	ui.Row().Style(s.AlignSelf(s.Start), s.Gap(5), s.Align(s.Center), s.Padding(2, 6), s.Radius(10), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Hex("#74431a")), s.Background(s.Hex("#382d20"))).Children(func() {
		if portrait != nil {
			portrait()
		}
		ui.Text(name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#fde68a")))
	})
}

func (p prototype) characterPill(id int, name string) {
	characterPill(name, func() {
		if id != 0 {
			p.gameImage(assetFile("characters", strconv.Itoa(id)), name, 16, 16, false)
		}
	})
}

func equipmentStatGroup(catalog locale.PresentationCatalog, printer *message.Printer, stats []nte.Stat, label string, muted bool) {
	if len(stats) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Padding(6, 0, 0, 0)).Children(func() {
		ui.Text(strings.ToUpper(label)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		for first := 0; first < len(stats); first += 2 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, stat := range stats[first:min(first+2, len(stats))] {
					label := firstLabel(catalog.Stats[stat.PropertyID], stat.PropertyID)
					display := statDisplay(printer, nte.Stat{Value: stat.Value, Percent: stat.Percent || displayPercent(stat.PropertyID)})
					color := s.Palette.Text
					if muted {
						color = s.Hex("#8593a9")
					}
					ui.Row().Style(s.Width(0), s.Grow(1), s.Gap(4), s.Padding(4), s.Align(s.Center), s.Radius(4), s.Background(s.Hex("#171b24"))).Children(func() {
						ui.Text(label).Style(s.Width(0), s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Tooltip(label)
						ui.Text(display).Style(s.FontSize(12), s.NoShrink(true), s.FontWeight(s.Bold), s.TextColor(color))
					})
				}
				if first+2 > len(stats) {
					ui.Box().Style(s.Width(0), s.Grow(1))
				}
			})
		}
	})
}
