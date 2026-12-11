package optimizer

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type geometryBlueprint struct {
	geometries []string
	placements []Placement
}

// BlueprintCache stores the expensive geometry-only packing results. Module
// statistics and objective weights do not affect these layouts, so subsequent
// optimizations of the same board can reuse them safely.
type BlueprintCache struct {
	mu      sync.RWMutex
	entries map[string][]geometryBlueprint
}

func NewBlueprintCache() *BlueprintCache {
	return &BlueprintCache{entries: make(map[string][]geometryBlueprint)}
}

func (c *BlueprintCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

func compatibleBlueprints(blueprints []geometryBlueprint, requirements [][]string) []geometryBlueprint {
	if len(requirements) == 0 {
		return blueprints
	}
	result := make([]geometryBlueprint, 0, len(blueprints))
	for _, blueprint := range blueprints {
		available := make(map[string]int, len(blueprint.geometries))
		for _, geometry := range blueprint.geometries {
			available[geometry]++
		}
		for _, required := range requirements {
			needed := make(map[string]int, len(required))
			for _, geometry := range required {
				needed[geometry]++
			}
			compatible := true
			for geometry, count := range needed {
				if available[geometry] < count {
					compatible = false
					break
				}
			}
			if compatible {
				result = append(result, blueprint)
				break
			}
		}
	}
	return result
}

func (s SearchSolver) geometryBlueprints(ctx context.Context, base Grid, candidates map[string][]Candidate) ([]geometryBlueprint, bool) {
	cacheKey := s.blueprintCacheKey(base, candidates)
	if s.BlueprintCache != nil {
		s.BlueprintCache.mu.RLock()
		cached, found := s.BlueprintCache.entries[cacheKey]
		s.BlueprintCache.mu.RUnlock()
		if found {
			return cached, true
		}
	}
	placements := map[string][]Placement{}
	keys := make([]string, 0, len(candidates))
	for geometry, pool := range candidates {
		shape, _ := s.Catalog.Shape(geometry)
		placements[geometry] = GeneratePlacements(base, geometry, shape)
		keys = append(keys, geometry)
		_ = pool
	}
	sort.Strings(keys)
	grid := base.Clone()
	currentGeometry := []string{}
	currentPlacements := []Placement{}
	geometryCounts := make(map[string]int, len(keys))
	seen := map[string]bool{}
	result := []geometryBlueprint{}
	complete := true
	var visit func()
	visit = func() {
		if !complete {
			return
		}
		select {
		case <-ctx.Done():
			complete = false
			return
		default:
		}
		anchor, found := firstFreeCell(grid)
		if !found {
			signatureParts := append([]string(nil), currentGeometry...)
			sort.Strings(signatureParts)
			signature := strings.Join(signatureParts, "|")
			if !seen[signature] {
				seen[signature] = true
				result = append(result, geometryBlueprint{geometries: append([]string(nil), currentGeometry...), placements: clonePlacements(currentPlacements)})
			}
			return
		}
		for _, geometry := range keys {
			if geometryCounts[geometry] >= len(candidates[geometry]) {
				continue
			}
			for _, placement := range placements[geometry] {
				if !containsPoint(placement.Cells, anchor) || !grid.CanPlace(placement.Cells) {
					continue
				}
				_ = grid.Place(placement.Cells)
				currentGeometry = append(currentGeometry, geometry)
				currentPlacements = append(currentPlacements, placement)
				geometryCounts[geometry]++
				visit()
				geometryCounts[geometry]--
				currentPlacements = currentPlacements[:len(currentPlacements)-1]
				currentGeometry = currentGeometry[:len(currentGeometry)-1]
				grid.Remove(placement.Cells)
			}
		}
	}
	visit()
	if complete && s.BlueprintCache != nil {
		s.BlueprintCache.mu.Lock()
		s.BlueprintCache.entries[cacheKey] = result
		s.BlueprintCache.mu.Unlock()
	}
	return result, complete
}

func (s SearchSolver) blueprintCacheKey(base Grid, candidates map[string][]Candidate) string {
	keys := make([]string, 0, len(candidates))
	for geometry := range candidates {
		keys = append(keys, geometry)
	}
	sort.Strings(keys)
	var key strings.Builder
	fmt.Fprintf(&key, "%dx%d:%v", base.Width, base.Height, base.bits)
	for _, geometry := range keys {
		shape, _ := s.Catalog.Shape(geometry)
		fmt.Fprintf(&key, "|%s:%d:%v:%t", geometry, min(len(candidates[geometry]), base.FreeCells()/len(shape.Cells)), shape.Cells, shape.AllowRotations)
	}
	return key.String()
}

func firstFreeCell(grid Grid) (Point, bool) {
	for y := 0; y < grid.Height; y++ {
		for x := 0; x < grid.Width; x++ {
			point := Point{X: x, Y: y}
			if !grid.Occupied(point) {
				return point, true
			}
		}
	}
	return Point{}, false
}

func containsPoint(points []Point, target Point) bool {
	for _, point := range points {
		if point == target {
			return true
		}
	}
	return false
}

func clonePlacements(input []Placement) []Placement {
	result := make([]Placement, len(input))
	for i, placement := range input {
		result[i] = placement
		result[i].Cells = append([]Point(nil), placement.Cells...)
	}
	return result
}
