package app

import (
	"nte-optimizer/internal/decoded"
	ntelocale "nte-optimizer/internal/locale"
	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/optimizer"
	"nte-optimizer/internal/scoring"
	"nte-optimizer/internal/target"
)

type optimizationReportInput struct {
	teamEffects        []TeamPreviewEffect
	buildArcScenario   arcScenarioResult
	currentArcScenario arcScenarioResult
	currentInventory   *nte.Inventory
	inventory          nte.Inventory
	profileID          string
	language           string
	plan               searchPlan
	profile            scoring.Character
	currentProfile     scoring.Character
	refs               scoring.References
	setCatalog         optimizer.SetCatalog
	displayCatalog     ntelocale.Catalog
	currentCharacter   *decoded.Character
	buildCharacter     *decoded.Character
	progression        ProgressionSimulation
	selectedWeapon     *decoded.Weapon
	weaponNote         string
	additional         map[string][]nte.Stat
	currentAdditional  map[string][]nte.Stat
	arcWeapons         map[string]decoded.Weapon
	arcNotes           map[string]string
	arcAdditional      map[string]map[string][]nte.Stat
	characterNames     map[int]string
	buildTarget        *target.BuildTarget
	objectives         []optimizer.ObjectiveGoal
	candidates         []optimizer.Candidate
	selected           []optimizer.Candidate
	solution           optimizer.Solution
	grid               optimizer.GridDefinition
	timeoutSeconds     int
	excludedEquipped   int
	includeEquipped    bool
	phaseMilliseconds  map[string]int64
}

func (s OptimizerService) buildOptimizationResult(input optimizationReportInput) OptimizationResult {
	moduleByID := make(map[string]nte.Module, len(input.candidates))
	for _, candidate := range input.candidates {
		moduleByID[candidate.Module.LocalID] = candidate.Module
	}
	optimizedModules, selectedModules := buildOptimizationModules(input.solution.Placements, moduleByID, input.profile, input.refs, input.characterNames)
	selectedCartridge, cartridgeBreakdown := findScoredCartridge(input.inventory.Cartridges, input.solution.SelectedCartridgeID, input.profile, input.refs)
	setDefinition := input.setCatalog.Definitions[input.solution.SelectedSetID]
	stats := optimizer.BuildStatSummary(input.profile, selectedModules, selectedCartridge, setDefinition, input.solution.SetMatchedCount, input.additional)
	var buffEffects []TeamPreviewEffect
	if input.teamEffects != nil {
		buffEffects = projectTeamBuffs(&stats, input.teamEffects, setDefinition, input.solution.SetMatchedCount)
	}
	buffEffects = append(buffEffects, input.buildArcScenario.rows...)
	displaySetDefinition := localizedSetDefinition(setDefinition, input.displayCatalog)
	mode := publicOptimizationMode(input.plan)
	if input.plan.approximate {
		input.solution.Complete = false
	}
	normalizePublicScore(&input.solution, optimizedModules, cartridgeBreakdown)
	explainRanking(&input.solution, stats.RankingStats(), input.objectives, mode)
	currentAdditional := input.currentAdditional
	if currentAdditional == nil {
		currentAdditional = input.additional
	}
	currentInventory := input.inventory
	if input.currentInventory != nil {
		currentInventory = *input.currentInventory
	}
	currentStats := buildCurrentEquipmentStats(currentInventory, input.currentProfile, input.setCatalog, currentAdditional, input.teamEffects)
	if currentStats == nil && input.currentCharacter != nil && (input.progression.Character != nil || input.progression.Arc != nil) {
		scanned := optimizer.BuildStatSummary(input.currentProfile, nil, nil, optimizer.SetDefinition{}, 0, currentAdditional)
		if input.teamEffects != nil {
			projectTeamBuffs(&scanned, input.teamEffects, optimizer.SetDefinition{}, 0)
		}
		currentStats = &scanned
	}
	goals, currentGoals, conditionalGoals, currentConditionalGoals := compareBuildGoals(input.buildTarget, stats, currentStats)
	damageBatch := s.prepareDamageBatch(input.buildCharacter, nil, input.language)
	damageBatch.buildArcBuffs = input.buildArcScenario.tagged
	damageBatch.setCurrent(input.currentCharacter, currentStats, input.currentArcScenario.tagged)
	alternatives := s.buildAlternatives(input.solution.Alternatives, alternativeBuildContext{
		teamEffects:    input.teamEffects,
		arcEffects:     input.buildArcScenario.rows,
		damageForBuild: damageBatch.evaluate, moduleByID: moduleByID, cartridges: input.inventory.Cartridges, profile: input.profile, refs: input.refs,
		characterNames: input.characterNames, setCatalog: input.setCatalog, additional: input.additional,
		objectives: input.objectives, mode: mode, approximate: input.plan.approximate, buildTarget: input.buildTarget,
		currentCharacter: input.currentCharacter, currentStats: currentStats, language: input.language, displayCatalog: input.displayCatalog,
		arcWeapons: input.arcWeapons, arcNotes: input.arcNotes, arcAdditional: input.arcAdditional,
	})
	input.solution.Alternatives = nil
	damageAnalysis := damageBatch.evaluate(stats)
	result := OptimizationResult{
		BuffEffects:   buffEffects,
		SchemaVersion: 1, ProfileID: input.profileID, Locale: input.language, OptimizationMode: mode, GridID: input.profile.GridID,
		PhaseMS: input.phaseMilliseconds, InventoryModules: len(input.inventory.Modules), EligibleCandidates: len(input.candidates), SelectedCandidates: len(input.selected),
		TimeoutSeconds: input.timeoutSeconds, Grid: input.grid, Solution: input.solution, Modules: optimizedModules,
		Cartridge: selectedCartridge, CartridgeBreakdown: cartridgeBreakdown, Stats: stats, Set: displaySetDefinition,
		Target: input.buildTarget, Goals: goals,
		Character: input.buildCharacter, Weapon: input.selectedWeapon, WeaponConditionalNote: input.weaponNote, ExcludedEquipped: input.excludedEquipped,
		CurrentStats: currentStats, CurrentGoals: currentGoals,
		ConditionalGoals: conditionalGoals, CurrentConditionalGoals: currentConditionalGoals,
		Alternatives: alternatives, Damage: damageAnalysis, IncludeEquipped: input.includeEquipped,
	}
	if input.progression.Character != nil || input.progression.Arc != nil {
		result.Progression = &input.progression
	}
	if selectedCartridge != nil {
		result.CartridgeEquippedCharacterName = input.characterNames[selectedCartridge.EquippedCharacterID]
	}
	return result
}

func publicOptimizationMode(plan searchPlan) string {
	if plan.requestedMode == "beta" {
		return "beta"
	}
	if plan.requestedMode == "exact-objective" || plan.requestedMode == "exact-score" {
		return plan.requestedMode
	}
	if plan.solverMode == "objective" {
		return "fast"
	}
	if plan.approximate {
		return "fast-" + plan.solverMode
	}
	return plan.solverMode
}

func compareBuildGoals(buildTarget *target.BuildTarget, stats optimizer.StatSummary, currentStats *optimizer.StatSummary) (goals, currentGoals, conditionalGoals, currentConditionalGoals []target.GoalProgress) {
	if buildTarget == nil {
		return nil, nil, nil, nil
	}
	goals = target.Compare(*buildTarget, stats.Derived)
	conditionalGoals = target.Compare(*buildTarget, stats.DerivedConditional)
	if currentStats != nil {
		currentGoals = target.Compare(*buildTarget, currentStats.Derived)
		currentConditionalGoals = target.Compare(*buildTarget, currentStats.DerivedConditional)
	}
	return goals, currentGoals, conditionalGoals, currentConditionalGoals
}
