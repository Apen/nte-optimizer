package app

import (
	"fmt"

	"nte-optimizer/internal/apperrors"
	"nte-optimizer/internal/decoded"
)

type Progression struct {
	Level        int `json:"level"`
	Breakthrough int `json:"breakthrough"`
}

// ProgressionSimulation overrides the active character and the selected owned
// Arc for one optimization. Each progression can be overridden independently.
type ProgressionSimulation struct {
	Character *Progression `json:"character,omitempty"`
	Arc       *Progression `json:"arc,omitempty"`
}

func (s OptimizerService) simulatedProgression() ProgressionSimulation {
	if s.WeightOverrides != nil && s.WeightOverrides.Progression != nil {
		return *s.WeightOverrides.Progression
	}
	return ProgressionSimulation{}
}

func (s OptimizerService) projectCharacterProgression(character *decoded.Character, progression Progression) (*decoded.Character, map[string]float64, error) {
	if character == nil {
		return nil, nil, apperrors.New("account_required", fmt.Errorf("character progression simulation requires an imported character"))
	}
	stats, ok, err := s.characterBaseStats(character.CharacterID, progression.Level, progression.Breakthrough)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, apperrors.New("invalid_character_progression", fmt.Errorf("game/characters/base_stats.json: missing stats[%q][%q]", fmt.Sprint(character.CharacterID), fmt.Sprintf("%d:%d", progression.Level, progression.Breakthrough)))
	}
	projected := *character
	projected.Level = progression.Level
	projected.BreakthroughLevel = progression.Breakthrough
	return &projected, stats, nil
}

func invalidArcProgression(err error) error {
	return apperrors.New("invalid_arc_progression", err)
}
