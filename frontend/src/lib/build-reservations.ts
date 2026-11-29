import type { WorkspaceCharacter } from '../types'

export function savedBuildReservations(characters: WorkspaceCharacter[]) {
  const modules = new Map<string, string>()
  const cartridges = new Map<string, string>()
  for (const character of [...characters].sort((a, b) => a.priority - b.priority)) {
    const build = character.build
    if (!build) continue
    for (const id of build.module_ids ?? []) {
      if (id && !modules.has(id)) modules.set(id, character.name)
    }
    if (build.cartridge_id && !cartridges.has(build.cartridge_id)) {
      cartridges.set(build.cartridge_id, character.name)
    }
  }
  return { modules, cartridges }
}
