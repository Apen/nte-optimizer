package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/message"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/buildinfo"
	"nte-optimizer/internal/locale"
	"nte-optimizer/internal/optimizer"
)

type prototype struct {
	searchOptions   *buildSearchOptions
	buildSession    *buildSession
	service         app.OptimizerService
	profiles        []app.ProfileSummary
	catalog         locale.PresentationCatalog
	lang, workspace string
	ctx             context.Context
	workers         *sync.WaitGroup
}

func main() {
	root := flag.String("project", "", "Override the application root containing game data")
	lang := flag.String("language", "", "Override presentation language (fr or en)")
	fixture := flag.String("inventory", "", "Inventory JSON to copy into the temporary workspace")
	workspace := flag.String("workspace", "", "Separate account workspace root for native validation")
	demo := flag.Bool("demo", false, "Run with the repository synthetic account in a temporary workspace")
	flag.Parse()
	if err := run(*root, *lang, *fixture, *workspace, *demo); err != nil {
		log.Fatal(err)
	}
}

func run(root, lang, inventory, workspace string, demo bool) error {
	root, err := resolveNativeRoot(root)
	if err != nil {
		return err
	}
	data := filepath.Join(root, "data")
	service := app.NewOptimizerService(data)
	service.Measure = true
	profiles, err := service.Profiles()
	if err != nil {
		return err
	}
	if len(profiles) == 0 {
		return fmt.Errorf("no optimizer profile in %s", data)
	}
	if workspace != "" && (inventory != "" || demo) {
		return fmt.Errorf("use -workspace, -inventory or -demo separately")
	}
	if demo && inventory != "" {
		return fmt.Errorf("use either -inventory or -demo")
	}
	if demo {
		inventory = filepath.Join(root, "internal", "testdata", "optimizer", "native_demo_inventory.json")
	}
	if inventory != "" {
		temporary, cleanup, err := demoWorkspace(inventory)
		if err != nil {
			return err
		}
		defer cleanup()
		workspace = temporary
	} else if workspace == "" {
		workspace, err = persistentWorkspace()
		if err != nil {
			return err
		}
	}
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(workspace, 0700); err != nil {
		return err
	}
	lang = startupLanguage(workspace, lang)
	catalog, err := locale.LoadPresentation(data, lang)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	p := prototype{service: service, profiles: profiles, catalog: catalog, lang: lang, workspace: workspace, ctx: ctx, workers: &workers}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: buildinfo.WindowTitle(catalog.UI["app_name"]), Width: 1180, Height: 760, MinWidth: 900, MinHeight: 600, Content: ui.View(p.desktop)})
	})
	return mygo.App.Run()
}

func demoWorkspace(inventory string) (string, func(), error) {
	data, err := os.ReadFile(inventory)
	if err != nil {
		return "", nil, err
	}
	snapshot, err := json.Marshal(struct {
		Version   int             `json:"schema_version"`
		Inventory json.RawMessage `json:"inventory"`
	}{1, data})
	if err != nil {
		return "", nil, err
	}
	root, err := os.MkdirTemp("", "nte-mygo-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() {
		if err := os.RemoveAll(root); err != nil {
			log.Print(err)
		}
	}
	err = os.Mkdir(filepath.Join(root, "workspace"), 0700)
	if err == nil {
		err = os.WriteFile(filepath.Join(root, "workspace", "account_snapshot.json"), snapshot, 0600)
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return root, cleanup, nil
}

func consolePieceColor(number int) string {
	colors := [...]string{"#be3247", "#087b94", "#097b5c", "#7450c4", "#9c5809", "#305fc2", "#a63ba2"}
	return colors[(number-1)%len(colors)]
}

func (p prototype) console(grid optimizer.GridDefinition, solution optimizer.Solution, modules []app.OptimizationModule, reservations map[string]string, printer *message.Printer) {
	cells := make(map[optimizer.Point]int, len(grid.Playable))
	for _, point := range grid.Playable {
		cells[point] = 0
	}
	for i, placement := range solution.Placements {
		for _, point := range placement.Cells {
			cells[point] = i + 1
		}
	}
	pinned := ui.NewSignal(0)
	hovered := ui.NewSignal(0)
	focused := ui.NewSignal(0)
	active := ui.NewMemo(func() int {
		if n := hovered.Get(); n != 0 {
			return n
		}
		if n := focused.Get(); n != 0 {
			return n
		}
		return pinned.Get()
	})
	for y := range grid.Height {
		ui.Row().Style(s.Gap(5)).Children(func() {
			for x := range grid.Width {
				number, ok := cells[optimizer.Point{X: x, Y: y}]
				size := s.Of(s.Width(48), s.Height(48), s.Radius(8))
				if !ok {
					ui.Box().Style(size, s.Background(s.Hex("#171b24")), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
					continue
				}
				if number == 0 {
					ui.Box().Style(size, s.Background(s.Palette.Border))
					continue
				}
				color := s.Hex(consolePieceColor(number))
				label := strings.ReplaceAll(p.catalog.UI["module_label"], "{number}", strconv.Itoa(number))
				ui.Button(strconv.Itoa(number)).Label(label).Style(size, s.TextColor(s.Hex("#ffffff")), s.FontWeight(s.Bold), s.Background(color), s.Dynamic(func() s.Attr {
					if active.Get() == number {
						return s.Of(s.Background(color), s.BorderStyle(s.Solid), s.BorderWidth(2), s.BorderColor(s.Hex("#f1f4f8")))
					}
					return s.Background(color)
				})).OnHover(func(in bool) {
					if in {
						hovered.Set(number)
					} else if hovered.Peek() == number {
						hovered.Set(0)
					}
				}).OnFocus(func(in bool) {
					if in {
						focused.Set(number)
					} else if focused.Peek() == number {
						focused.Set(0)
					}
				}).OnClick(func() {
					pinned.Set(number)
				})
			}
		})
	}
	hint := ui.Text(p.catalog.UI["hover_grid_piece_hint"]).Style(s.TextColor(s.Palette.TextMuted))
	open := ui.NewSignal(false)
	ui.Watch(active.Get, func(number, _ int) { open.Set(number != 0) })
	ui.Watch(open.Get, func(value, previous bool) {
		if previous && !value {
			pinned.Set(0)
			hovered.Set(0)
			focused.Set(0)
		}
	})
	ui.Popover(hint, open, func(panel ui.Element) {
		panel.Style(s.Width(310), s.Padding(0))
		panel.Children(func() {
			ui.Dynamic(func() {
				index := active.Get() - 1
				if index < 0 || index >= len(solution.Placements) {
					return
				}
				id := solution.Placements[index].ModuleID
				for _, entry := range modules {
					if entry.Module.LocalID != id {
						continue
					}
					item := entry.Module
					ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(10), s.Background(s.Hex("#171b24"))).Children(func() {
						title := strings.ReplaceAll(p.catalog.UI["module_label"], "{number}", strconv.Itoa(index+1))
						p.moduleHeader(item, title, false)
						p.resultModuleStats(item, printer)
						if owner := reservations[id]; owner != "" {
							p.reservationLabel(owner)
						}
					})
					break
				}
			})
		})
	})
}
