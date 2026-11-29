import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import en from '../../../data/presentation/en.json'
import { applyLocalization } from '../i18n'
import { PresentationProvider } from '../presentation'
import type { Result, WorkspaceCharacter } from '../types'
import { ResultView } from './build-results'

const catalog = { ...en, locale: 'en' }
const result: Result = {
  optimization_mode: 'exact',
  profile_id: 'test',
  character: { characterId: 1036, name: 'Test character', level: 1, breakthroughLevel: 0, awakenLevel: 0 },
  grid: { width: 0, height: 0, playable: [] },
  solution: {
    score: 1, module_score: 1, cartridge_score: 0, set_bonus_score: 0,
    complete: true, visited_states: 1, placements: [],
    ranking: { score: 1, equipment: 1, objectives: 0, structure: 0 },
  },
  set: { id: '', name: '', required_geometries: [] },
  modules: [],
  stats: { completeness: '', missing_sources: [], sources: {}, derived: {}, derived_conditional: {} },
  excluded_equipped: 0,
  include_equipped: false,
}

function mount(onSaveBuild: (build: Result) => Promise<void>, build = result, characters: WorkspaceCharacter[] = []) {
  render(
    <PresentationProvider catalog={catalog}>
      <ResultView result={build} profileName="Test profile" characters={characters} onSaveBuild={onSaveBuild} reservations={{ modules: new Map(), cartridges: new Map() }}
        pinned={[]} excluded={[]} onPin={vi.fn()} onExclude={vi.fn()} goals={[]} disabledGoals={[]} mainStats={[]} />
    </PresentationProvider>,
  )
  return screen.getByRole('button', { name: 'Save build #1' })
}

beforeEach(() => applyLocalization('en', catalog))

it('confirms the save only after it succeeds', async () => {
  let finishSave!: () => void
  const onSaveBuild = vi.fn(() => new Promise<void>(resolve => { finishSave = resolve }))
  const button = mount(onSaveBuild)
  fireEvent.click(button)
  expect(onSaveBuild).toHaveBeenCalledWith(result)
  expect(button).toBeDisabled()
  expect(screen.getByRole('status')).toBeEmptyDOMElement()

  finishSave()
  await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Build #1 saved.'))
  expect(button).toBeEnabled()
})

it('uses the scanned owner of the cartridge in the selected alternative', () => {
  const cartridge = { local_id: 'main', game_item_id: 'core', set_id: 'set', set_name: 'Test set', main_stats: [], sub_stats: [], equipped_character_id: 10 }
  const otherCartridge = { ...cartridge, local_id: 'alternative', equipped_character_id: 20 }
  const alternative = {
    ...result,
    solution: { ...result.solution, ranking: { score: 0.5, equipment: 0.5, objectives: 0, structure: 0 } },
    cartridge: otherCartridge,
  }
  const characters = [
    { character_id: 10, name: 'First scanned owner', level: 1, awaken_level: 0, priority: 1 },
    { character_id: 20, name: 'Second scanned owner', level: 1, awaken_level: 0, priority: 2 },
  ]
  mount(vi.fn(), { ...result, cartridge, cartridge_equipped_character_name: 'First scanned owner', alternatives: [alternative] }, characters)
  fireEvent.click(screen.getByRole('button', { name: /^Equipment/ }))
  expect(screen.getByText('First scanned owner')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Show build 2' }))
  expect(screen.getByText('Second scanned owner')).toBeInTheDocument()
  expect(screen.queryByText('First scanned owner')).not.toBeInTheDocument()
})

it('explains a failed save and lets the user retry', async () => {
  const log = vi.spyOn(console, 'error').mockImplementation(() => {})
  try {
    const button = mount(vi.fn().mockRejectedValue(new Error('save failed')))
    fireEvent.click(button)
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Could not save build #1.'))
    expect(button).toBeEnabled()
  } finally {
    log.mockRestore()
  }
})
