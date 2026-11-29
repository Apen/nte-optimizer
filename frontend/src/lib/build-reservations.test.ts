import { expect, it } from 'vitest'
import type { WorkspaceCharacter } from '../types'
import { savedBuildReservations } from './build-reservations'

it('uses the highest-priority saved build for shared equipment', () => {
  const characters: WorkspaceCharacter[] = [
    { character_id: 20, name: 'Second', level: 1, awaken_level: 0, priority: 2,
      build: { character_id: 20, profile_id: 'second', module_ids: ['shared', 'second-only'], cartridge_id: 'cartridge', updated_at: '' } },
    { character_id: 10, name: 'First', level: 1, awaken_level: 0, priority: 1,
      build: { character_id: 10, profile_id: 'first', module_ids: ['shared'], cartridge_id: 'cartridge', updated_at: '' } },
  ]
  const { modules, cartridges } = savedBuildReservations(characters)
  expect(modules.get('shared')).toBe('First')
  expect(modules.get('second-only')).toBe('Second')
  expect(modules.has('free')).toBe(false)
  expect(cartridges.get('cartridge')).toBe('First')
})
