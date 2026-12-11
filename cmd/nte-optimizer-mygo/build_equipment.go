package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

func (p prototype) buildConstraints(modules []nte.Module, rules *ui.Signal[map[string]moduleRule], running *ui.Signal[bool], toggle func(string, moduleRule)) {
	t := p.catalog.UI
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
					if index := slices.IndexFunc(modules, func(item nte.Module) bool { return item.LocalID == id }); index >= 0 {
						item := modules[index]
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
