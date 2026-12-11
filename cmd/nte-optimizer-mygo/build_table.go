package main

import (
	"maps"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const buildTableScrollbar = 12

// Build tables use explicit minimum widths so the frozen rank and action
// columns stay visible even when the remaining columns scroll horizontally.
func buildTable[T any, K comparable, V ui.ListValue[T]](data V, key func(T) K, columns []ui.TableColumn, height float32, render func(T, int), headerHelp map[string]string) *ui.TableElement[T, K] {
	for i := range columns {
		column := &columns[i]
		headingRoom := float32(utf8.RuneCountInString(column.Title))*5.7 + 18
		if column.Sortable {
			headingRoom += 12
		}
		column.Width = max(column.Width, column.MinWidth, headingRoom)
		column.MinWidth = column.Width
	}
	layout := ui.NewSignalFunc(ui.TableLayout{}, ui.TableLayout.Equal)
	context := ui.Current()
	placer := &buildTablePlacer{height: height, columns: columns, layout: layout, context: context}
	headerBackground := s.Hex("#171b24")
	var table *ui.TableElement[T, K]
	ui.Box().Style(s.Width(s.Fill), s.Height(height), s.Radius(8), s.BorderStyle(s.Solid), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip)).Placer(placer).Children(func() {
		table = ui.Table(data, key, columns, render).Style(s.Background(headerBackground)).Columns(layout).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: buildTableScrollbar, ThumbWidth: 6}).
			HeaderCell(func(cell ui.Element, index int) {
				column := columns[index]
				cell.Style(s.FontSize(12), s.FontWeight(s.Bold), s.Padding(6, 9), s.Background(headerBackground))
				cell.Tooltip(firstLabel(headerHelp[column.ID], column.Title))
				if index == len(columns)-1 {
					// The resize handle remains usable. Its stroke should not mark
					// the space reserved for the scrollbar as another column.
					cell.DrawOver(func(p *ui.Painter, r ui.Rect) {
						p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + r.H/4, W: 1, H: r.H / 2}, headerBackground, 0)
					})
				}
			})
		table.Rows.Style(s.Background(s.Hex("#1e2430"))).RowStyle(s.Of(s.BorderStyle(s.Solid), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Hex("#283245"))))
		placer.table = table.Element
	})
	return table
}

type buildTablePlacer struct {
	table         ui.Element
	columns       []ui.TableColumn
	layout        *ui.Signal[ui.TableLayout]
	context       *ui.Context
	width, height float32
	autoWidths    map[string]float32
}

func (p *buildTablePlacer) ContentSize() (float32, float32) { return 0, p.height }

func (p *buildTablePlacer) Place(width, height float32) {
	p.table.Place(0, 0, width, height)
	if width <= 0 || p.width == width {
		return
	}
	p.width = width
	p.context.Post(func() {
		if !p.table.Valid() || p.width != width {
			return
		}
		current := p.layout.Peek()
		resized := make(map[string]float32)
		for id, value := range current.Widths {
			if prior, ok := p.autoWidths[id]; !ok || value != prior {
				resized[id] = value
			}
		}
		p.autoWidths = fitBuildColumns(p.columns, width-buildTableScrollbar, resized)
		current.Widths = maps.Clone(p.autoWidths)
		maps.Copy(current.Widths, resized)
		p.layout.Set(current)
	})
}

func fitBuildColumns(columns []ui.TableColumn, width float32, resized map[string]float32) map[string]float32 {
	var nominal, flexible float32
	for _, column := range columns {
		if value, ok := resized[firstLabel(column.ID, column.Title)]; ok {
			nominal += value
			continue
		}
		nominal += column.Width
		if !column.Fixed {
			flexible += column.Width
		}
	}
	scale := float32(1)
	if flexible > 0 && width > nominal {
		scale += (width - nominal) / flexible
	}
	widths := make(map[string]float32, len(columns))
	for _, column := range columns {
		if !column.Fixed {
			id := firstLabel(column.ID, column.Title)
			if _, manual := resized[id]; !manual {
				widths[id] = column.Width * scale
			}
		}
	}
	return widths
}
