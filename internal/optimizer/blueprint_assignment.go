package optimizer

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
)

type assignmentJob struct {
	blueprint geometryBlueprint
	first     int
}

func runAssignmentWorkers(jobs []assignmentJob, workerCount int, stopped *atomic.Bool, evaluate func(assignmentJob)) {
	if workerCount <= 0 || len(jobs) == 0 {
		return
	}
	queue := make(chan assignmentJob)
	var workers sync.WaitGroup
	workers.Add(workerCount)
	for range workerCount {
		go func() {
			defer workers.Done()
			for job := range queue {
				evaluate(job)
			}
		}()
	}
	for _, job := range jobs {
		if stopped.Load() {
			break
		}
		queue <- job
	}
	close(queue)
	workers.Wait()
}

func prepareAssignmentJobs(blueprints []geometryBlueprint, byGeometry map[string][]Candidate, assignmentTotal uint64, maxWorkers int) ([]assignmentJob, int) {
	jobs := make([]assignmentJob, 0, len(blueprints))
	for _, blueprint := range blueprints {
		groups := blueprintGroups(blueprint)
		if len(blueprints) < maxWorkers && assignmentTotal > 50000 && len(groups) > 0 {
			for first := 0; first <= len(byGeometry[groups[0].geometry])-groups[0].count; first++ {
				jobs = append(jobs, assignmentJob{blueprint: blueprint, first: first})
			}
		} else {
			jobs = append(jobs, assignmentJob{blueprint: blueprint, first: -1})
		}
	}
	return jobs, min(maxWorkers, len(jobs))
}

func blueprintAssignmentTotal(blueprints []geometryBlueprint, byGeometry map[string][]Candidate) uint64 {
	var total uint64
	for _, blueprint := range blueprints {
		combinations := uint64(1)
		for _, group := range blueprintGroups(blueprint) {
			combinations = saturatingMultiply(combinations, binomial(len(byGeometry[group.geometry]), group.count))
		}
		if math.MaxUint64-total < combinations {
			return math.MaxUint64
		}
		total += combinations
	}
	return total
}

func binomial(n, k int) uint64 {
	if k < 0 || n < k {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	result := uint64(1)
	for i := 1; i <= k; i++ {
		factor := uint64(n - k + i)
		divisor := uint64(i)
		g := gcd(factor, divisor)
		factor /= g
		divisor /= g
		g = gcd(result, divisor)
		result /= g
		divisor /= g
		if result > math.MaxUint64/factor {
			return math.MaxUint64
		}
		result = result * factor / divisor
	}
	return result
}

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func saturatingMultiply(left, right uint64) uint64 {
	if left == 0 || right == 0 {
		return 0
	}
	if left > math.MaxUint64/right {
		return math.MaxUint64
	}
	return left * right
}

type blueprintGroup struct {
	geometry string
	count    int
}

func blueprintGroups(blueprint geometryBlueprint) []blueprintGroup {
	counts := map[string]int{}
	for _, geometry := range blueprint.geometries {
		counts[geometry]++
	}
	keys := make([]string, 0, len(counts))
	for geometry := range counts {
		keys = append(keys, geometry)
	}
	sort.Strings(keys)
	groups := make([]blueprintGroup, 0, len(keys))
	for _, geometry := range keys {
		groups = append(groups, blueprintGroup{geometry: geometry, count: counts[geometry]})
	}
	return groups
}

func prepareBlueprintAssignments(blueprint geometryBlueprint) ([]Placement, map[string][]int) {
	placements := make([]Placement, len(blueprint.placements))
	slots := make(map[string][]int)
	for i, template := range blueprint.placements {
		placement := template
		placement.Cells = append([]Point(nil), template.Cells...)
		placements[i] = placement
		geometry := blueprint.geometries[i]
		slots[geometry] = append(slots[geometry], i)
	}
	return placements, slots
}

func assignBlueprintModules(placements []Placement, slots map[string][]int, groups []blueprintGroup, selected []Candidate) {
	selectedIndex := 0
	for _, group := range groups {
		for slotIndex := 0; slotIndex < group.count; slotIndex++ {
			placements[slots[group.geometry][slotIndex]].ModuleID = selected[selectedIndex].Module.LocalID
			selectedIndex++
		}
	}
}
