package main

import (
	"log"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/buildinfo"
	"nte-optimizer/internal/updatecheck"
)

func (p prototype) checkUpdate() *ui.Signal[*updatecheck.Result] {
	result := ui.NewSignal[*updatecheck.Result](nil)
	window := ui.Current()
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		value, err := updatecheck.CheckNative(p.ctx, updatecheck.HTTPClient(), buildinfo.Version)
		if err != nil {
			log.Print(err)
			return
		}
		if value.Available {
			window.Post(func() { result.Set(&value) })
		}
	}()
	return result
}

func updateDialog(result *ui.Signal[*updatecheck.Result], t map[string]string, open func(string)) {
	ui.DialogFor(result, func(value *updatecheck.Result, panel ui.Element) {
		panel.Label(t["update_available_title"]).Style(s.Width(525), s.Padding(22), s.Gap(12))
		panel.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(t["update_available_eyebrow"]).Style(s.TextColor(s.Palette.TextMuted))
				ui.Button("×").Label(t["mygo_close"]).OnClick(func() { result.Set(nil) })
			})
			ui.Text(t["update_available_title"]).Style(s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text(strings.NewReplacer("{current}", value.CurrentVersion, "{latest}", value.LatestVersion).Replace(t["update_available_description"]))
			ui.Text(t["update_preserves_data"]).Style(s.Width(s.Fill), s.Padding(12), s.Radius(8), s.Background(s.Hex("#17352f")), s.TextColor(s.Hex("#a7f3d0")))
			ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
				ui.Button(t["update_later"]).OnClick(func() { result.Set(nil) })
				ui.PrimaryButton(t["update_download"]).Disabled(!updatecheck.NativeDownloadURL(value.DownloadURL)).OnClick(func() { open(value.DownloadURL) })
			})
		})
	})
}
