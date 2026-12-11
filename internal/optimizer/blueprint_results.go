package optimizer

import (
	"sort"
	"strings"
	"sync"
	"time"
)

type solutionLeaderboard struct {
	mu      sync.Mutex
	best    Solution
	leaders []Solution
	indexes map[string]int
	limit   int
}

func newSolutionLeaderboard(seed Solution, limit int) *solutionLeaderboard {
	limit = max(1, limit)
	board := &solutionLeaderboard{
		best:    seed,
		leaders: make([]Solution, 0, limit),
		indexes: make(map[string]int, limit),
		limit:   limit,
	}
	if len(seed.Placements) > 0 {
		board.leaders, board.indexes = retainTopSolution(board.leaders, board.indexes, seed, limit)
	}
	return board
}

func (b *solutionLeaderboard) snapshot() (Solution, []Solution) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.best, append([]Solution(nil), b.leaders...)
}

func (b *solutionLeaderboard) merge(solutions []Solution) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, solution := range solutions {
		b.leaders, b.indexes = retainTopSolution(b.leaders, b.indexes, solution, b.limit)
	}
	if len(b.leaders) > 0 {
		b.best = b.leaders[0]
	}
}

func finalizeBlueprintSolution(metrics SearchMetrics, best Solution, leaders []Solution, visited, pruned uint64, assignmentDuration time.Duration, evaluationNS int64, statCacheHits, statCacheMisses uint64, complete bool) Solution {
	best.Visited = visited
	metrics.Evaluated = visited
	metrics.Pruned = pruned
	metrics.AssignmentNS = assignmentDuration.Nanoseconds()
	metrics.EvaluationNS = evaluationNS
	metrics.StatCacheHits = statCacheHits
	metrics.StatCacheMisses = statCacheMisses
	best.Metrics = metrics
	best.Complete = complete
	if len(leaders) > 1 {
		best.Alternatives = append([]Solution(nil), leaders[1:]...)
	}
	return best
}

func blueprintSolution(total, moduleScore float64, bonus BonusResult, placements []Placement) Solution {
	return Solution{
		Score: total, ModuleScore: moduleScore, SetBonusScore: bonus.SetBonusScore, CartridgeScore: bonus.CartridgeScore,
		WeaponScore: bonus.WeaponScore, SelectedWeaponID: bonus.WeaponID,
		SelectedCartridgeID: bonus.CartridgeID, SelectedSetID: bonus.SetID, SetMatchedCount: bonus.MatchedCount,
		Placements: clonePlacements(placements), Complete: true,
	}
}

func retainTopSolution(leaders []Solution, indexes map[string]int, candidate Solution, limit int) ([]Solution, map[string]int) {
	signature := solutionSignature(candidate)
	if index, found := indexes[signature]; found {
		if leaders[index].Score >= candidate.Score {
			return leaders, indexes
		}
		leaders[index] = candidate
	} else {
		leaders = append(leaders, candidate)
	}
	sort.SliceStable(leaders, func(i, j int) bool {
		if leaders[i].Score == leaders[j].Score {
			return solutionSignature(leaders[i]) < solutionSignature(leaders[j])
		}
		return leaders[i].Score > leaders[j].Score
	})
	if len(leaders) > limit {
		leaders = leaders[:limit]
	}
	indexes = make(map[string]int, len(leaders))
	for index, solution := range leaders {
		indexes[solutionSignature(solution)] = index
	}
	return leaders, indexes
}

func solutionSignature(solution Solution) string {
	moduleIDs := make([]string, len(solution.Placements))
	for index, placement := range solution.Placements {
		moduleIDs[index] = placement.ModuleID
	}
	sort.Strings(moduleIDs)
	return solution.SelectedWeaponID + "|" + solution.SelectedCartridgeID + "|" + solution.SelectedSetID + "|" + strings.Join(moduleIDs, ",")
}

func seededSolution(seed []Placement, candidates []Candidate, evaluator GlobalBonusEvaluator) Solution {
	best := Solution{Complete: true}
	if len(seed) == 0 {
		return best
	}
	scores := map[string]float64{}
	for _, candidate := range candidates {
		scores[candidate.Module.LocalID] = candidate.Score
	}
	for _, placement := range seed {
		best.ModuleScore += scores[placement.ModuleID]
	}
	bonus := evaluator.Evaluate(seed)
	// An exact evaluator returns no cartridge when the seed violates a hard
	// objective or set constraint. Do not let such a seed become the incumbent.
	if _, exact := evaluator.(CartridgeSetEvaluator); exact && bonus.CartridgeID == "" {
		return Solution{Complete: true}
	}
	best.Score = best.ModuleScore + bonus.Score
	best.SetBonusScore = bonus.SetBonusScore
	best.CartridgeScore = bonus.CartridgeScore
	best.WeaponScore = bonus.WeaponScore
	best.SelectedCartridgeID = bonus.CartridgeID
	best.SelectedWeaponID = bonus.WeaponID
	best.SelectedSetID = bonus.SetID
	best.SetMatchedCount = bonus.MatchedCount
	best.Placements = append([]Placement(nil), seed...)
	return best
}
