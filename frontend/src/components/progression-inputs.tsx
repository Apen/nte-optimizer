import { t } from '../i18n'
import type { Progression } from '../types'

export function ProgressionInputs({ label, scanned, value, onChange }: {
  label: string
  scanned: Progression
  value?: Progression
  onChange: (value?: Progression) => void
}) {
  return <fieldset className="min-w-0 rounded-lg border border-slate-700 p-3">
    <legend className="px-1 text-sm font-semibold text-slate-200">{label}</legend>
    <label className="flex items-center gap-2 text-sm text-slate-300">
      <input type="checkbox" checked={value !== undefined} onChange={event => onChange(event.target.checked ? scanned : undefined)} />
      {t('simulate_progression')}
    </label>
    {value && <div className="mt-2 grid grid-cols-2 gap-3">
      <label className="grid gap-1 text-sm text-slate-300">
        {t('level')}
        <input className="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1" type="number" min={1} step={1}
          value={Number.isFinite(value.level) ? value.level : ''}
          onChange={event => onChange({ ...value, level: event.target.valueAsNumber })} />
      </label>
      <label className="grid gap-1 text-sm text-slate-300">
        {t('progression_ascension')}
        <input className="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1" type="number" min={0} step={1}
          value={Number.isFinite(value.breakthrough) ? value.breakthrough : ''}
          onChange={event => onChange({ ...value, breakthrough: event.target.valueAsNumber })} />
      </label>
    </div>}
  </fieldset>
}
