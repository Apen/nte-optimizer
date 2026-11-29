import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import fr from '../../../data/presentation/fr.json'
import { applyLocalization } from '../i18n'
import { ModulePieceCard } from './equipment-cards'
import { PresentationProvider } from '../presentation'

describe('ModulePieceCard activation', () => {
  it('keeps inactive imported substats visible and identifies their status', () => {
    const item = {
      geometry: 'H_2',
      main_stats: [{ property_id: 'AtkAdd', value: 12, percent: false }],
      sub_stats: [{ property_id: 'CritBase', value: 0.03, percent: true }],
      sub_stats_active: false,
    }
    const { rerender } = render(<ModulePieceCard item={item} title="test module" />)
    expect(screen.getByText('secondary_attributes_inactive')).toBeTruthy()
    expect(screen.getByText('CritBase')).toBeTruthy()
    expect(screen.getByText('3.0 %')).toBeTruthy()
    expect(screen.getByText('AtkAdd')).toBeTruthy()

    rerender(<ModulePieceCard item={{ ...item, sub_stats_active: true }} title="test module" />)
    expect(screen.queryByText('secondary_attributes_inactive')).toBeNull()
    expect(screen.getByText('secondary_attributes')).toBeTruthy()
  })

  it('shows a local reservation alongside the scanned owner and labels projected levels', () => {
    const catalog = { ...fr, locale: 'fr' }
    applyLocalization('fr', catalog)
    try {
      render(
        <PresentationProvider catalog={catalog}>
          <ModulePieceCard title="Module" ownerCharacter={{ id: 10, name: 'Scanned character' }} reservedBy="Saved character"
            item={{ geometry: 'H_2', level: 0, simulated_main_stat_level: 20, main_stats: [], sub_stats: [], sub_stats_active: true }} />
        </PresentationProvider>,
      )
      expect(screen.getByText('Scanned character')).toBeInTheDocument()
      expect(screen.getByText('Réservé par Saved character')).toBeInTheDocument()
      expect(screen.getByText('Simulé au niv. 20 · Niveau actuel : 0')).toBeInTheDocument()
    } finally {
      applyLocalization('en', { ...catalog, locale: 'en', ui: {} })
    }
  })
})
