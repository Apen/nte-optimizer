package optimizer

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type candidateReduction struct {
	usable     []Candidate
	projection statProjection
	statValues int
	profiles   int
}

// solveByBlueprint separates the geometric puzzle from item selection. A
// geometry multiset needs to be laid out only once because neither statistics
// nor set activation depend on the position of a module inside the board.
func (s SearchSolver) solveByBlueprint(ctx context.Context, base Grid, candidates []Candidate, bonusEvaluator GlobalBonusEvaluator, seed []Placement) (Solution, bool, error) {
	started := time.Now()
	metrics := SearchMetrics{InputCandidates: len(candidates)}
	var projection statProjection
	metrics.RetainedCandidates = len(candidates)
	usable, byGeometry, err := s.prepareCandidatePools(candidates)
	if err != nil {
		return Solution{}, false, err
	}
	keepBest := max(1, s.KeepBest)
	statReductionKeepBest := s.StatReductionKeepBest
	if statReductionKeepBest < 1 {
		statReductionKeepBest = keepBest
	}

	if s.BlueprintCache != nil {
		s.BlueprintCache.mu.RLock()
		_, metrics.CacheHit = s.BlueprintCache.entries[s.blueprintCacheKey(base, byGeometry)]
		s.BlueprintCache.mu.RUnlock()
	}
	blueprints, complete := s.geometryBlueprints(ctx, base, byGeometry)
	blueprints = compatibleBlueprints(blueprints, s.GeometryRequirements)
	if len(s.RequiredIDs) > 0 {
		requiredGeometry := []string{}
		for _, candidate := range usable {
			if s.RequiredIDs[candidate.Module.LocalID] {
				requiredGeometry = append(requiredGeometry, candidate.Module.Geometry)
			}
		}
		if len(requiredGeometry) != len(s.RequiredIDs) {
			blueprints = nil
		} else {
			blueprints = compatibleBlueprints(blueprints, [][]string{requiredGeometry})
		}
	}
	metrics.BlueprintNS = time.Since(started).Nanoseconds()
	metrics.Blueprints = len(blueprints)
	if len(blueprints) == 0 {
		if s.Exact {
			return Solution{Complete: complete && ctx.Err() == nil, Metrics: metrics}, true, nil
		}
		return Solution{}, false, nil
	}
	metrics.TheoreticalBeforeReduction = blueprintAssignmentTotal(blueprints, byGeometry)
	if evaluator, ok := bonusEvaluator.(CartridgeSetEvaluator); ok && s.Exact && !s.DisableStatReduction {
		reductionStarted := time.Now()
		reduction := s.reduceBlueprintCandidates(base, usable, byGeometry, blueprints, evaluator, statReductionKeepBest)
		usable = reduction.usable
		projection = reduction.projection
		metrics.StatValues = reduction.statValues
		metrics.StatProfiles = reduction.profiles
		metrics.RetainedCandidates = len(usable)
		metrics.DominatedCandidates = metrics.InputCandidates - metrics.RetainedCandidates
		metrics.ReductionNS = time.Since(reductionStarted).Nanoseconds()
	}
	assignmentTotal := blueprintAssignmentTotal(blueprints, byGeometry)
	metrics.Theoretical = assignmentTotal
	assignmentStarted := time.Now()
	var groupOptions map[blueprintGroup][]groupOption
	if !s.DisableGroups {
		groupOptions = prepareGroupOptions(ctx, blueprints, byGeometry)
	}
	jobList, workerCount := prepareAssignmentJobs(blueprints, byGeometry, assignmentTotal, runtime.GOMAXPROCS(0))
	best := seededSolution(seed, usable, bonusEvaluator)
	if !placementsContainRequired(best.Placements, s.RequiredIDs) {
		best = Solution{Complete: true}
	}
	leaderboard := newSolutionLeaderboard(best, keepBest)
	var progressMu sync.Mutex
	var lastProgress uint64
	var visited atomic.Uint64
	var pruned atomic.Uint64
	var evaluationNS atomic.Int64
	var statCacheHits, statCacheMisses atomic.Uint64
	var stopped atomic.Bool
	evaluate := func(job assignmentJob) {
		blueprint := job.blueprint
		best, leaders := leaderboard.snapshot()
		leaderIndex := make(map[string]int, len(leaders))
		for i, solution := range leaders {
			leaderIndex[solutionSignature(solution)] = i
		}
		defer func() { leaderboard.merge(leaders) }()
		evaluateBonus := bonusEvaluator.Evaluate
		var evaluateVariants func([]Placement, func(BonusResult))
		if evaluator, ok := bonusEvaluator.(CartridgeSetEvaluator); ok {
			if s.Exact {
				if !s.DisableStatReduction {
					counts := &statCacheCounts{}
					evaluateVariants = evaluator.cachedBlueprintEvaluations(blueprint.geometries, keepBest, projection, counts)
					defer func() { statCacheHits.Add(counts.hits); statCacheMisses.Add(counts.misses) }()
				} else {
					evaluateVariants = evaluator.prepareBlueprintEvaluations(blueprint.geometries)
				}
			} else {
				evaluateBonus = evaluator.prepareBlueprintEvaluator(blueprint.geometries)
			}
		}
		groups := blueprintGroups(blueprint)
		bounds := make([][][]float64, len(groups))
		var statBound func([]Candidate, int) float64
		if evaluator, ok := bonusEvaluator.(CartridgeSetEvaluator); ok && len(evaluator.objectives) > 0 && !s.DisableBound {
			statBound = evaluator.prepareStatBound(groups, byGeometry)
		}
		requiredSuffix := make([][]int, len(groups))
		suffix := make([]float64, len(groups)+1)
		for g := len(groups) - 1; g >= 0; g-- {
			pool := byGeometry[groups[g].geometry]
			requiredSuffix[g] = make([]int, len(pool)+1)
			for i := len(pool) - 1; i >= 0; i-- {
				requiredSuffix[g][i] = requiredSuffix[g][i+1]
				if s.RequiredIDs[pool[i].Module.LocalID] {
					requiredSuffix[g][i]++
				}
			}
			bounds[g] = combinationBounds(byGeometry[groups[g].geometry], groups[g].count)
			suffix[g] = math.Nextafter(suffix[g+1]+bounds[g][0][groups[g].count], math.Inf(1))
		}
		bonusBound := bonusEvaluator.UpperBound()
		if evaluator, ok := bonusEvaluator.(CartridgeSetEvaluator); ok {
			bonusBound = evaluator.blueprintUpperBound(blueprint.geometries)
		}
		placements, slots := prepareBlueprintAssignments(blueprint)
		selected := make([]Candidate, 0, len(blueprint.placements))
		currentModuleScore := 0.0
		acceptBonus := func(bonus BonusResult) {
			if math.IsInf(bonus.Score, -1) {
				return
			}
			total := currentModuleScore + bonus.Score
			if total > best.Score || len(best.Placements) == 0 {
				best = blueprintSolution(total, currentModuleScore, bonus, placements)
			}
			if len(leaders) < keepBest || total >= leaders[len(leaders)-1].Score {
				leaders, leaderIndex = retainTopSolution(leaders, leaderIndex, blueprintSolution(total, currentModuleScore, bonus, placements), keepBest)
			}
		}
		var chooseGroups func(int, float64)
		chooseGroups = func(groupIndex int, moduleScore float64) {
			if stopped.Load() {
				return
			}
			if !s.DisableBound && len(leaders) == keepBest {
				upper := moduleScore + suffix[groupIndex] + bonusBound
				if statBound != nil && groupIndex < len(groups) {
					upper = math.Min(upper, moduleScore+suffix[groupIndex]+statBound(selected, groupIndex))
				}
				if upper < leaders[len(leaders)-1].Score-1e-9*math.Max(1, math.Abs(upper)) {
					pruned.Add(1)
					return
				}
			}
			if ctx.Err() != nil {
				stopped.Store(true)
				return
			}
			if visited.Load()&1023 == 0 {
				select {
				case <-ctx.Done():
					stopped.Store(true)
					return
				default:
				}
			}
			if groupIndex == len(groups) {
				currentVisited := visited.Add(1)
				assignBlueprintModules(placements, slots, groups, selected)
				if !placementsContainRequired(placements, s.RequiredIDs) {
					return
				}
				var evaluationStarted time.Time
				if s.Measure {
					evaluationStarted = time.Now()
				}
				currentModuleScore = moduleScore
				if evaluateVariants != nil {
					evaluateVariants(placements, acceptBonus)
				} else {
					acceptBonus(evaluateBonus(placements))
				}
				if s.Measure {
					evaluationNS.Add(time.Since(evaluationStarted).Nanoseconds())
				}
				bestScore := best.Score
				if s.Progress != nil && currentVisited&16383 == 0 {
					progressMu.Lock()
					if currentVisited > lastProgress {
						lastProgress = currentVisited
						s.Progress(SearchProgress{Pruned: pruned.Load(), Visited: currentVisited, Total: assignmentTotal, BestScore: bestScore, ElapsedMS: time.Since(started).Milliseconds(), Candidates: len(usable), Workers: workerCount})
					}
					progressMu.Unlock()
				}
				return
			}
			group := groups[groupIndex]
			pool := byGeometry[group.geometry]
			if len(pool) < group.count {
				return
			}
			if options, ok := groupOptions[group]; ok {
				for _, option := range options {
					if stopped.Load() {
						return
					}
					if groupIndex == 0 && job.first >= 0 && option.indices[0] != job.first {
						continue
					}
					found := 0
					for _, index := range option.indices {
						if s.RequiredIDs[pool[index].Module.LocalID] {
							found++
						}
					}
					if found != requiredSuffix[groupIndex][0] {
						pruned.Add(1)
						continue
					}
					for _, index := range option.indices {
						selected = append(selected, pool[index])
					}
					chooseGroups(groupIndex+1, moduleScore+option.score)
					selected = selected[:len(selected)-group.count]
				}
				return
			}
			var combinations func(int, int, float64)
			combinations = func(start, remaining int, score float64) {
				if ctx.Err() != nil {
					stopped.Store(true)
					return
				}
				if requiredSuffix[groupIndex][start] > remaining {
					pruned.Add(1)
					return
				}
				if !s.DisableBound {
					upper := moduleScore + score + bounds[groupIndex][start][remaining] + suffix[groupIndex+1] + bonusBound
					cut := len(leaders) == keepBest && upper < leaders[len(leaders)-1].Score-1e-9*math.Max(1, math.Abs(upper))
					if cut {
						pruned.Add(1)
						return
					}
				}
				if remaining == 0 {
					chooseGroups(groupIndex+1, moduleScore+score)
					return
				}
				for i := start; i <= len(pool)-remaining && !stopped.Load(); i++ {
					if groupIndex == 0 && remaining == group.count && job.first >= 0 && i != job.first {
						if s.RequiredIDs[pool[i].Module.LocalID] {
							break
						}
						continue
					}
					selected = append(selected, pool[i])
					combinations(i+1, remaining-1, score+pool[i].Score)
					selected = selected[:len(selected)-1]
					if s.RequiredIDs[pool[i].Module.LocalID] {
						break
					}
				}
			}
			combinations(0, group.count, 0)
		}
		chooseGroups(0, 0)
	}
	runAssignmentWorkers(jobList, workerCount, &stopped, evaluate)
	best, leaders := leaderboard.snapshot()
	best = finalizeBlueprintSolution(metrics, best, leaders, visited.Load(), pruned.Load(), time.Since(assignmentStarted), evaluationNS.Load(), statCacheHits.Load(), statCacheMisses.Load(), complete && !stopped.Load() && ctx.Err() == nil)
	if s.Progress != nil {
		s.Progress(SearchProgress{Finished: best.Complete, Pruned: pruned.Load(), Visited: best.Visited, Total: assignmentTotal, BestScore: best.Score, ElapsedMS: time.Since(started).Milliseconds(), Candidates: len(usable), Workers: workerCount})
	}
	return best, true, nil
}

func (s SearchSolver) reduceBlueprintCandidates(base Grid, usable []Candidate, byGeometry map[string][]Candidate, blueprints []geometryBlueprint, evaluator CartridgeSetEvaluator, statReductionKeepBest int) candidateReduction {
	maxSlots := map[string]int{}
	for _, blueprint := range blueprints {
		for _, group := range blueprintGroups(blueprint) {
			maxSlots[group.geometry] = max(maxSlots[group.geometry], group.count)
		}
	}
	reduced := evaluator.reduceStatCandidates(usable, s.Catalog, base.FreeCells(), statReductionKeepBest, s.RequiredIDs, maxSlots)
	retained := make(map[string]bool, len(reduced))
	for _, candidate := range reduced {
		retained[candidate.Module.LocalID] = true
	}
	for geometry, pool := range byGeometry {
		filtered := pool[:0]
		for _, candidate := range pool {
			if retained[candidate.Module.LocalID] {
				filtered = append(filtered, candidate)
			}
		}
		byGeometry[geometry] = filtered
	}
	projection := evaluator.statProjection()
	profiles := map[string]bool{}
	scratch := projection.scratch()
	for _, candidate := range reduced {
		key, _ := projection.key([]Placement{{ModuleID: candidate.Module.LocalID}}, &scratch)
		profiles[fmt.Sprint(candidate.Module.Geometry, "|", key, "|", math.Float64bits(candidate.Score))] = true
	}
	return candidateReduction{
		usable:     reduced,
		projection: projection,
		statValues: len(projection.values),
		profiles:   len(profiles),
	}
}

func (s SearchSolver) prepareCandidatePools(candidates []Candidate) ([]Candidate, map[string][]Candidate, error) {
	usable := make([]Candidate, 0, len(candidates))
	byGeometry := map[string][]Candidate{}
	for _, candidate := range candidates {
		if candidate.Score <= 0 && !s.Exact {
			continue
		}
		if _, err := s.Catalog.Shape(candidate.Module.Geometry); err != nil {
			return nil, nil, err
		}
		usable = append(usable, candidate)
		byGeometry[candidate.Module.Geometry] = append(byGeometry[candidate.Module.Geometry], candidate)
	}
	for geometry := range byGeometry {
		sort.SliceStable(byGeometry[geometry], func(i, j int) bool {
			left, right := byGeometry[geometry][i], byGeometry[geometry][j]
			if left.Priority != right.Priority {
				return left.Priority > right.Priority
			}
			if left.Score != right.Score {
				return left.Score > right.Score
			}
			return left.Module.LocalID < right.Module.LocalID
		})
	}
	return usable, byGeometry, nil
}

func placementsContainRequired(placements []Placement, required map[string]bool) bool {
	if len(required) == 0 {
		return true
	}
	found := make(map[string]bool, len(required))
	for _, placement := range placements {
		if required[placement.ModuleID] {
			found[placement.ModuleID] = true
		}
	}
	return len(found) == len(required)
}
