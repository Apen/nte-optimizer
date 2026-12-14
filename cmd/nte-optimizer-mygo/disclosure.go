package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sectionDisclosure(open *ui.Signal[bool], label string, summary func() string, style ...s.Attr) *ui.CollapsibleParts {
	disclosure := ui.CollapsibleBase(open)
	disclosure.Trigger.Label(label).Style(s.Width(s.Fill), s.MinHeight(38), s.Align(s.Center), s.Gap(10), s.Padding(6, 10),
		s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed))).Style(style...).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold))
		if summary != nil {
			ui.Text(summary).Style(s.MaxWidth(250), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		disclosureMark(open)
	})
	return disclosure
}

func subsectionDisclosure(open *ui.Signal[bool], label string, summary func() string) *ui.CollapsibleParts {
	return sectionDisclosure(open, label, summary,
		s.BorderColor(s.Transparent), s.Background(s.Transparent), s.MinHeight(34), s.Padding(4, 8))
}

func disclosureMark(open *ui.Signal[bool]) {
	mark := ui.Box().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Radius(6), s.Background(s.Palette.Background),
		s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			center := r.Center()
			color := p.Theme().TextMuted
			p.Fill(ui.Rect{X: center.X - 5, Y: center.Y - .75, W: 10, H: 1.5}, color, .75)
			if !open.Peek() {
				p.Fill(ui.Rect{X: center.X - .75, Y: center.Y - 5, W: 1.5, H: 10}, color, .75)
			}
		})
	ui.Watch(open.Get, func(_, _ bool) { mark.Repaint() })
}
