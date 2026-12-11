package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nte-optimizer/internal/app"
	"nte-optimizer/internal/datafiles"
)

type rotationTemplate struct {
	Reaction      string
	RequiredSteps []string `json:"required_steps"`
	Steps         []rotationTemplateStep
}
type rotationTemplateStep struct {
	ID                 string
	Actor              json.RawMessage
	Label              string
	Prefer             []int
	Consumes, Requires []string
	RequiresReaction   bool `json:"requires_reaction"`
}
type rotationStep struct {
	rotationTemplateStep
	Character int
	Buff      *burstStep
}

func readRotationInputs(dataDir string, activeID int) (rotationTemplate, map[int]string, bool, error) {
	layout := datafiles.New(dataDir)
	data, err := os.ReadFile(layout.Game("combat", "rotations.json"))
	if err != nil {
		return rotationTemplate{}, nil, false, err
	}
	var catalog struct{ Characters map[int]rotationTemplate }
	if err = json.Unmarshal(data, &catalog); err != nil {
		return rotationTemplate{}, nil, false, err
	}
	template, ok := catalog.Characters[activeID]
	if !ok {
		return rotationTemplate{}, nil, false, nil
	}
	data, err = os.ReadFile(layout.DecodeCatalog("characters.json"))
	if err != nil {
		return rotationTemplate{}, nil, false, err
	}
	var characters struct {
		Characters map[int]struct {
			EsperType string `json:"esper_type"`
		}
	}
	if err = json.Unmarshal(data, &characters); err != nil {
		return rotationTemplate{}, nil, false, err
	}
	types := make(map[int]string, len(characters.Characters))
	for id, character := range characters.Characters {
		types[id] = character.EsperType
	}
	return template, types, true, nil
}

func suggestRotation(result app.OptimizationResult, template rotationTemplate, types map[int]string) ([]rotationStep, string, error) {
	allies := make([]int, 0, len(result.TeamAllies))
	for _, ally := range result.TeamAllies {
		allies = append(allies, ally.CharacterID)
	}
	assigned := make([]rotationStep, 0, len(template.Steps))
	available := map[string]bool{}
	for _, step := range template.Steps {
		row := rotationStep{rotationTemplateStep: step}
		var actor string
		if err := json.Unmarshal(step.Actor, &actor); err == nil {
			if actor == "active" {
				row.Character = result.Character.CharacterID
			} else if actor != "buffs" {
				for _, id := range append(slices.Clone(step.Prefer), allies...) {
					if slices.Contains(allies, id) && types[id] == actor {
						row.Character = id
						break
					}
				}
			}
		} else {
			var id int
			if err := json.Unmarshal(step.Actor, &id); err != nil {
				return nil, "", fmt.Errorf("invalid rotation actor in %q: %w", step.ID, err)
			}
			if slices.Contains(allies, id) {
				row.Character = id
			}
		}
		if row.Character != 0 {
			available[step.ID] = true
		}
		assigned = append(assigned, row)
	}
	hasAll := func(ids []string) bool {
		return !slices.ContainsFunc(ids, func(id string) bool { return !available[id] })
	}
	reactionReady := hasAll(template.RequiredSteps)
	playable := slices.DeleteFunc(assigned, func(step rotationStep) bool {
		return !hasAll(step.Requires) || (!reactionReady && step.RequiresReaction)
	})
	remaining := []app.TeamPreviewEffect{}
	for _, effect := range result.BuffEffects {
		action := firstLabel(effect.RotationAction, effect.Trigger)
		sources := effect.SourceIDs
		if len(sources) == 0 {
			sources = []int{effect.CharacterID}
		}
		if !slices.ContainsFunc(playable, func(step rotationStep) bool {
			return slices.Contains(sources, step.Character) && slices.Contains(step.Consumes, action)
		}) {
			remaining = append(remaining, effect)
		}
	}
	steps := []rotationStep{}
	for _, step := range playable {
		if string(step.Actor) == `"buffs"` {
			for _, buff := range planBurst(remaining) {
				steps = append(steps, rotationStep{Character: buff.character, Buff: &buff})
			}
		} else if step.Character != 0 {
			steps = append(steps, step)
		}
	}
	if !reactionReady {
		return steps, template.Reaction, nil
	}
	return steps, "", nil
}

func (p prototype) suggestedRotation(result app.OptimizationResult, characters []app.WorkspaceCharacter) bool {
	if result.Character == nil || p.service.DataDir == "" {
		return false
	}
	template, types, ok, err := readRotationInputs(p.service.DataDir, result.Character.CharacterID)
	if err != nil {
		log.Print(err)
		return false
	}
	if !ok {
		return false
	}
	steps, missing, err := suggestRotation(result, template, types)
	if err != nil {
		log.Print(err)
		return false
	}
	t := p.catalog.UI
	ui.Text(t["rotation_suggested_title"]).Role(ui.RoleHeading).Level(3).Style(s.FontWeight(s.Bold))
	ui.Text(t["rotation_suggested_note"])
	if missing != "" {
		ui.Text(strings.ReplaceAll(t["rotation_missing_reaction"], "{reaction}", t[missing])).Role(ui.RoleStatus).Style(s.TextColor(s.Hex("#fde68a")))
	}
	ui.Column().Role(ui.RoleList).Label(t["rotation_suggested_title"]).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i, step := range steps {
			name := result.Character.Name
			if step.Character != result.Character.CharacterID {
				name = ""
				if step.Buff != nil {
					name = step.Buff.name
				}
				if index := slices.IndexFunc(characters, func(item app.WorkspaceCharacter) bool { return item.CharacterID == step.Character }); index >= 0 {
					name = characters[index].Name
				}
			}
			label := firstLabel(step.Label, "rotation_action_skill")
			if step.Buff != nil {
				label = "rotation_action_" + step.Buff.action
			}
			p.rotationRow(i+1, step.Character, name, false, func() {
				ui.Text(name).Style(s.FontWeight(s.Bold))
				ui.Text(t[label])
				if step.Buff != nil {
					names := []string{}
					for _, effect := range step.Buff.effects {
						names = append(names, p.effectName(effect))
					}
					ui.Text(strings.Join(names, " · ")).Style(s.TextColor(s.Palette.TextMuted))
				}
			})
		}
	})
	return true
}

func (p prototype) rotationRow(number, characterID int, name string, finish bool, content func()) {
	background, badge := s.Hex("#171b24"), s.Palette.SurfacePressed
	if finish {
		background, badge = s.Hex("#172d29"), s.Hex("#205844")
	}
	ui.Row().Role(ui.RoleListItem).Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10), s.Padding(9), s.Radius(6), s.Background(background)).Children(func() {
		ui.Text(strconv.Itoa(number)).Style(s.Padding(3, 7), s.Radius(10), s.FontWeight(s.Bold), s.Background(badge))
		if characterID != 0 && p.service.DataDir != "" {
			p.gameImage(assetFile("characters", strconv.Itoa(characterID)), name, 36, 36, false)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(content)
	})
}
