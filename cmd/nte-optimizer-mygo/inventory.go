package main

import (
	"cmp"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/datafiles"
	"nte-optimizer/internal/decoded"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
)

type inventoryCard struct {
	ownerID                                                        int
	groupID                                                        string
	subInactive                                                    bool
	key, title, group, search, asset, description, owner, quantity string
	meta                                                           []string
	main, sub                                                      []nte.Stat
}

type inventoryPage struct {
	kind, title, groupLabel string
	cards                   []inventoryCard
	insideDesktop           bool
}

func (p prototype) inventory(kind string, characters []app.WorkspaceCharacter, equipment *app.EquipmentCatalog) {
	if equipment == nil {
		ui.Text(p.catalog.UI["error"])
		return
	}
	root := datafiles.New(p.service.DataDir).Game("images")
	aliases := map[string]string{}
	if kind == "resources" {
		data, err := os.ReadFile(filepath.Join(root, "resources", "aliases.json"))
		if err == nil {
			var file struct {
				Aliases map[string]string `json:"aliases"`
			}
			if err = json.Unmarshal(data, &file); err == nil {
				aliases = file.Aliases
			}
		}
		if err != nil && !os.IsNotExist(err) {
			log.Print(err)
		}
	}
	page := makeInventoryPage(kind, *equipment, characters, p.catalog, aliases, p.lang)
	page.insideDesktop = true
	inventoryView(page, p.catalog, root, p.lang)
}

func makeInventoryPage(kind string, equipment app.EquipmentCatalog, characters []app.WorkspaceCharacter, catalog locale.PresentationCatalog, aliases map[string]string, lang string) inventoryPage {
	t := catalog.UI
	view := inventoryPage{kind: kind, title: t["count_"+kind]}
	number := message.NewPrinter(language.Make(lang))
	localizedOrder := collate.New(language.Make(lang))
	owners := map[int]string{}
	reserved := savedGearReservations(characters)
	for _, character := range characters {
		owners[character.CharacterID] = character.Name
	}
	owner := func(id int, reservedBy string) string {
		if id == 0 && reservedBy != "" {
			return ""
		}
		if id == 0 {
			return t["available_state"]
		}
		return firstLabel(owners[id], t["owner_unknown"])
	}
	details := func(quality string, level int, locked bool) []string {
		fields := []string{firstLabel(catalog.Qualities[strings.ToLower(strings.TrimSpace(quality))], quality, t["unknown_quality"]), t["level"] + " " + number.Sprintf("%d", level)}
		if locked {
			fields = append(fields, t["locked"])
		}
		return fields
	}
	reserve := func(fields []string, name string) []string {
		if name != "" {
			return append(fields, strings.ReplaceAll(t["reserved_by_character"], "{name}", name))
		}
		return fields
	}
	switch kind {
	case "modules":
		view.groupLabel = t["shape"]
		for _, item := range equipment.Modules {
			localizedShape := catalog.Geometries[item.Geometry]
			shape := firstLabel(localizedShape, item.Geometry)
			title := item.SetName
			meta := details(item.Quality, item.Level, item.Locked)
			if title == "" {
				title = strings.ReplaceAll(t["module_label"], "{number}", shape)
			} else if title != shape && shape != "" {
				meta = append(meta, shape)
			}
			if localizedShape == "" && item.Area > 0 {
				cells := t["cells"]
				if item.Area == 1 {
					cells = t["cell"]
				}
				meta = append(meta, number.Sprintf("%d %s", item.Area, cells))
			}
			if item.SimulatedMainStatLevel > 0 {
				meta = append(meta, moduleUpgradeLabel(t, item))
			}
			view.cards = append(view.cards, inventoryCard{key: item.LocalID, title: title, owner: owner(item.EquippedCharacterID, reserved.modules[item.LocalID]), ownerID: item.EquippedCharacterID, group: shape, groupID: item.Geometry, search: item.Geometry + " " + item.SetName, asset: assetFile("equipment/module", item.GameItemID), subInactive: item.Level == 0 && item.SimulatedMainStatLevel == 0, meta: reserve(meta, reserved.modules[item.LocalID]), main: item.MainStats, sub: item.SubStats})
		}
	case "cartridges":
		view.groupLabel = t["set"]
		for _, item := range equipment.Cartridges {
			title := firstLabel(item.SetName, item.SetID)
			meta := details(item.Quality, item.Level, item.Locked)
			var effects []string
			for _, text := range setTierDescriptions(catalog, item.SetID) {
				description, _ := formatGameEffect(text, nil, number)
				effects = append(effects, description)
			}
			view.cards = append(view.cards, inventoryCard{key: item.LocalID, title: title, owner: owner(item.EquippedCharacterID, reserved.cartridges[item.LocalID]), ownerID: item.EquippedCharacterID, description: strings.Join(effects, "\n"), group: title, groupID: item.SetID, search: item.SetID, asset: assetFile("equipment/core", item.GameItemID), meta: reserve(meta, reserved.cartridges[item.LocalID]), main: item.MainStats, sub: item.SubStats})
		}
	case "arcs":
		arcs := slices.Clone(equipment.Arcs)

		slices.SortStableFunc(arcs, func(a, b app.EquipmentCatalogArc) int {
			if a.Level != b.Level {
				return cmp.Compare(b.Level, a.Level)
			}
			if qualityRank(a.Quality) != qualityRank(b.Quality) {
				return cmp.Compare(qualityRank(b.Quality), qualityRank(a.Quality))
			}
			return localizedOrder.CompareString(firstLabel(a.Name, a.ForkID), firstLabel(b.Name, b.ForkID))
		})
		for _, item := range arcs {
			compatible := make([]string, 0, len(item.CompatibleCharacters))
			for _, character := range item.CompatibleCharacters {
				compatible = append(compatible, character.Name)
			}
			meta := details(item.Quality, item.Level, false)
			meta = append(meta, strings.NewReplacer("{breakthrough}", number.Sprintf("%d", item.Breakthrough), "{star}", number.Sprintf("%d", item.Star)).Replace(t["arc_details"]))
			description := item.Description
			if passive := item.ActivePassive; passive != nil {
				description = strings.TrimSpace(passive.Title + "\n" + passive.Description)
			}
			effectKey := item.ForkID + "_" + strconv.Itoa(item.Star)
			if text := catalog.ForkEffects[effectKey]; text != "" {
				var unresolved bool
				description, unresolved = formatGameEffect(text, catalog.ForkEffectParameters[effectKey], number)
				if unresolved {
					description += "\n" + t["effect_values_unresolved"]
				}
			}
			view.cards = append(view.cards, inventoryCard{key: item.ID.Key(), owner: firstLabel(item.EquippedCharacterName, owner(item.EquippedCharacterID, "")), ownerID: item.EquippedCharacterID, title: firstLabel(item.Name, item.ForkID), search: item.ForkID + " " + item.Quality + " " + strings.Join(compatible, " "), asset: assetFile("forks", item.ForkID), meta: meta, description: description})
		}
	case "resources":
		resources := slices.Clone(equipment.Resources)
		slices.SortStableFunc(resources, func(a, b decoded.Resource) int {
			if a.Quantity != b.Quantity {
				return cmp.Compare(b.Quantity, a.Quantity)
			}
			return localizedOrder.CompareString(firstLabel(a.Name, a.ItemID), firstLabel(b.Name, b.ItemID))
		})
		for index, item := range resources {
			asset := firstLabel(aliases[item.ItemID], strings.ReplaceAll(item.ItemID, "×", "x"))
			view.cards = append(view.cards, inventoryCard{key: strconv.Itoa(index), title: firstLabel(item.Name, item.ItemID), search: item.ItemID, asset: assetFile("resources", asset), quantity: number.Sprintf("%d", item.Quantity)})
		}
	}
	for i := range view.cards {
		item := &view.cards[i]
		var terms strings.Builder
		terms.WriteString(item.title)
		terms.WriteByte(' ')
		terms.WriteString(item.search)
		for _, stats := range [][]nte.Stat{item.main, item.sub} {
			for _, stat := range stats {
				terms.WriteByte(' ')
				terms.WriteString(firstLabel(catalog.Stats[stat.PropertyID], stat.PropertyID))
			}
		}
		item.search = strings.ToLower(terms.String())
	}
	return view
}

func assetFile(dir, id string) string {
	if id == "" || strings.ContainsAny(id, "/\\:") || id == "." || id == ".." {
		return ""
	}
	return filepath.Join(dir, id+".png")
}

func firstLabel(labels ...string) string {
	for _, label := range labels {
		if label != "" {
			return label
		}
	}
	return ""
}

func qualityRank(quality string) int {
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "orange", "gold", "yellow":
		return 5
	case "purple", "violet":
		return 4
	case "blue":
		return 3
	case "green":
		return 2
	case "white":
		return 1
	default:
		return 0
	}
}

func inventoryView(page inventoryPage, catalog locale.PresentationCatalog, root, lang string) {
	t := catalog.UI
	printer := message.NewPrinter(language.Make(lang))
	query := ui.NewSignal("")
	group := ui.NewSignal("")
	main := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	sub := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	groups := map[string]string{"": t["all"]}
	mains, subs := map[string]string{}, map[string]string{}
	statLabel := func(stat nte.Stat) string { return firstLabel(catalog.Stats[stat.PropertyID], stat.PropertyID) }
	for _, item := range page.cards {
		if item.groupID != "" {
			groups[item.groupID] = item.group
		}
		for _, stat := range item.main {
			mains[stat.PropertyID] = statLabel(stat)
		}
		for _, stat := range item.sub {
			subs[stat.PropertyID] = statLabel(stat)
		}
	}
	optionList := func(values map[string]string) []selectOption {
		options := make([]selectOption, 0, len(values))
		for id, label := range values {
			options = append(options, selectOption{id, label})
		}
		order := collate.New(language.Make(lang))
		slices.SortFunc(options, func(a, b selectOption) int {
			if a.id == "" || b.id == "" {
				return strings.Compare(a.id, b.id)
			}
			return cmp.Or(order.CompareString(a.label, b.label), strings.Compare(a.id, b.id))
		})
		return options
	}
	includes := func(stats []nte.Stat, filters []string) bool {
		for _, filter := range filters {
			if !slices.ContainsFunc(stats, func(stat nte.Stat) bool { return stat.PropertyID == filter }) {
				return false
			}
		}
		return true
	}
	visible := ui.NewMemoFunc(func() []inventoryCard {
		needle := strings.ToLower(strings.TrimSpace(query.Get()))
		groupID := group.Get()
		mainFilters, subFilters := main.Get(), sub.Get()
		found := make([]inventoryCard, 0, len(page.cards))
		for _, item := range page.cards {
			if groupID != "" && item.groupID != groupID || !includes(item.main, mainFilters) || !includes(item.sub, subFilters) {
				continue
			}
			if strings.Contains(item.search, needle) {
				found = append(found, item)
			}
		}
		return found
	}, func(a, b []inventoryCard) bool {
		return slices.EqualFunc(a, b, func(a, b inventoryCard) bool { return a.key == b.key })
	})
	selected := ui.NewSignal[*inventoryCard](nil)
	images := map[string]*ui.Bitmap{}
	zoom := ui.NewSignal[*inventoryCard](nil)
	imageFor := func(asset string) *ui.Bitmap {
		if asset == "" || root == "" {
			return nil
		}
		picture, seen := images[asset]
		if !seen {
			raw, err := os.ReadFile(filepath.Join(root, asset))
			if err == nil {
				picture, err = ui.DecodeBitmap(raw)
			}
			if err != nil && !os.IsNotExist(err) {
				log.Print(err)
			}
			images[asset] = picture
		}
		return picture
	}
	renderOwner := func(item inventoryCard) {
		if item.owner == "" {
			return
		}
		if item.ownerID == 0 {
			ui.Text(item.owner).Style(s.FontSize(11), s.TextColor(s.Hex("#a7f3d0")))
			return
		}
		characterPill(item.owner, func() {
			if portrait := imageFor(assetFile("characters", strconv.Itoa(item.ownerID))); portrait != nil {
				ui.Image(portrait).Style(s.Width(16), s.Height(16))
			}
		})
	}
	renderImage := func(item inventoryCard) {
		if picture := imageFor(item.asset); picture != nil {
			ui.Button("").Label(t["enlarge_image"]+" · "+item.title).Style(s.Padding(3), s.Background(s.Hex("#171b24")), s.BorderColor(s.Hex("#171b24"))).OnClick(func() { zoom.Set(&item) }).Children(func() {
				size := float32(48)
				if page.kind == "resources" {
					size = 76
				}
				ui.Image(picture).Style(s.Width(size), s.Height(size))
			})
		}
	}
	statsView := func(stats []nte.Stat, label string) {
		if len(stats) == 0 {
			return
		}
		ui.Text(label).Style(s.FontWeight(s.Bold))
		for _, stat := range stats {
			value := printer.Sprintf("%.2f", stat.Value)
			if stat.Percent || displayPercent(stat.PropertyID) {
				value = printer.Sprintf("%.2f%%", 100*stat.Value)
			}
			ui.Text(statLabel(stat) + " · " + value)
		}
	}
	countLabel := func(n int) string {
		key := "imported_many"
		if n == 1 {
			key = "imported_one"
		}
		return strings.ReplaceAll(t[key], "{count}", printer.Sprintf("%d", n))
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 36), s.Gap(16)).Children(func() {
		search := strings.ReplaceAll(t["search_collection"], "{title}", strings.ToLower(page.title))
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.End), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(210)).Children(func() {
				ui.Text(strings.ToUpper(t["account_inventory"])).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text(page.title).Style(s.FontSize(42), s.FontWeight(s.Bold))
				ui.Text(countLabel(len(page.cards))).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.TextInput(query).Placeholder(search).Label(search).Style(s.Width(218))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		if page.groupLabel != "" {
			mainOptions, subOptions := optionList(mains), optionList(subs)
			idle := ui.NewSignal(false)
			picker := func(selected *ui.Signal[[]string], options []selectOption, label string) {
				removableOptionPicker(selected, options, idle, label, func() string {
					if len(selected.Get()) == 0 {
						return t["all"]
					}
					return t["add"]
				}, s.Width(s.Fill))
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(8), s.Radius(8), s.Background(s.Hex("#1c222d")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.End), s.Wrap(true)).Children(func() {
					filter := func(label string, content func()) {
						ui.Column().Style(s.Grow(1), s.MinWidth(138), s.Gap(4)).Children(func() {
							ui.Text(strings.ToUpper(label)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Bold))
							content()
						})
					}
					filter(page.groupLabel, func() {
						optionSelect(ui.SelectBase(group), func() []selectOption { return optionList(groups) }, page.groupLabel, func() string {
							return groups[group.Get()]
						}, func(id string) bool { return group.Get() == id })
					})
					filter(t["main_attributes"], func() {
						picker(main, mainOptions, t["main_attributes"])
					})
					filter(t["secondary_attributes"], func() {
						picker(sub, subOptions, t["secondary_attributes"])
					})
					ui.Text(func() string {
						n := len(visible.Get())
						key := "many_" + page.kind
						if n == 1 {
							key = "one_" + strings.TrimSuffix(page.kind, "s")
						}
						return printer.Sprintf("%d", n) + " " + t[key]
					}).Style(s.Padding(5, 9), s.Radius(9), s.Background(s.Palette.SurfacePressed), s.FontSize(11))
				})
				activeFilters := func(selected *ui.Signal[[]string], options []selectOption, label string) {
					ui.Show(func() bool { return len(selected.Get()) > 0 }, func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							removableOptionChips(selected, options, idle, t["remove_filter"])
						})
					})
				}
				activeFilters(main, mainOptions, t["main_attributes"])
				activeFilters(sub, subOptions, t["secondary_attributes"])
			})
		}
		ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
			ui.Text(func() string {
				message := query.Get()
				if len(main.Get()) > 0 || len(sub.Get()) > 0 {
					message = t["filters_active"]
				}
				if message == "" {
					return t["no_imported_item"]
				}
				return strings.ReplaceAll(t["no_search_result"], "{query}", message)
			})
		})
		renderCard := func(item inventoryCard) {
			equipmentCard(item.title, func() {
				equipmentCardHeader(page.kind, func() {
					renderImage(item)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Button("").Label(item.title).Style(s.Padding(0), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(func() { selected.Set(&item) }).Children(func() {
							ui.Text(item.title).Style(s.Width(s.Fill), s.FontSize(15), s.FontWeight(s.Bold))
						})
						if item.quantity != "" {
							ui.Text(item.quantity).Style(s.FontSize(22), s.FontWeight(s.Bold))
						}
						if len(item.meta) != 0 {
							meta := strings.Join(item.meta, " · ")
							if page.kind == "arcs" && len(item.meta) > 1 {
								meta = strings.Join(item.meta[:len(item.meta)-1], " · ") + "\n" + item.meta[len(item.meta)-1]
							}
							ui.Text(meta).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						}
						renderOwner(item)
					})
				})
				if page.kind == "arcs" {
					if item.description != "" {
						arcCardEffect(t["arc_effect"], func() {
							ui.Text(item.description).Style(s.FontSize(12))
						})
					}
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
					mainLabel := t["main_attributes"]
					if page.kind == "cartridges" {
						mainLabel = t["main_attribute"]
					}
					equipmentStatGroup(catalog, printer, item.main, mainLabel, false)
					secondary := t["secondary_attributes"]
					if item.subInactive {
						secondary = t["secondary_attributes_inactive"]
					}
					equipmentStatGroup(catalog, printer, item.sub, secondary, item.subInactive)
					if page.kind == "cartridges" && item.description != "" {
						ui.Text(item.description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		}
		{
			viewport := ui.Current().Size()
			columns := ui.NewMemo(func() int {
				width := viewport.Get().Width - 72
				if page.insideDesktop && viewport.Get().Width >= 1024 {
					width -= 240
				}
				return max(1, min(3, int((width+14)/354)))
			})
			rows := ui.NewMemoFunc(func() [][]inventoryCard {
				count := columns.Get()
				items := visible.Get()
				result := make([][]inventoryCard, 0, (len(items)+count-1)/count)
				for row := range slices.Chunk(items, count) {
					result = append(result, row)
				}
				return result
			}, nil)
			estimatedHeight := float32(315)
			if page.kind == "resources" {
				estimatedHeight = 120
			}
			ui.List(rows, func(row []inventoryCard) string { return row[0].key }, func(row []inventoryCard, _ ui.ListRow) {
				cardGridRow(columns.Peek(), len(row), func(i int) { renderCard(row[i]) }, s.Padding(0, 0, 14))
			}).EstimatedRowHeight(estimatedHeight).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		}
		ui.DialogFor(zoom, func(item *inventoryCard, panel ui.Element) {
			if picture := imageFor(item.asset); picture != nil {
				panel.Label(item.title).Style(s.Width(430), s.Padding(12), s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Image(picture).Style(s.Width(380), s.Height(360))
					ui.Text(item.title)
					ui.Button(t["mygo_close"]).OnClick(func() { zoom.Set(nil) })
				})
			}
		})
		ui.DialogFor(selected, func(item *inventoryCard, panel ui.Element) {
			if item == nil {
				return
			}
			panel.Label(item.title).Style(s.Padding(20), s.Width(440), s.MaxHeight(420), s.Gap(8))
			panel.Children(func() {
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.Text(item.title).Style(s.FontSize(20), s.FontWeight(s.Bold))
						renderOwner(*item)
						if item.quantity != "" {
							ui.Text(item.quantity).Style(s.FontSize(22), s.FontWeight(s.Bold))
						}
						for _, field := range item.meta {
							ui.Text(field)
						}
						statsView(item.main, t["main_attributes"])
						secondary := t["secondary_attributes"]
						if item.subInactive {
							secondary = t["secondary_attributes_inactive"]
						}
						statsView(item.sub, secondary)
						if page.kind == "cartridges" && item.description != "" {
							ui.Text(item.description).Style(s.MaxWidth(400))
						}
					})
				})
				ui.Button(t["mygo_close"]).OnClick(func() { selected.Set(nil) })
			})
		})
	})
}
