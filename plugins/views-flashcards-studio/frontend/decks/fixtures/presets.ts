/** The count of a vault and the presets that schedule its decks. */
import { StopReason } from '../../lib/stop'
import { DEFAULT_SETTINGS, formatSettings, type SettingsMessage } from '../../lib/wire/settings'
import type { PresetsClient } from '../api/presets'
import type { Settings } from '../lib/types'
import type { BudgetKeys, PresetCardsDue, VaultCardsDue } from '../lib/vault/types'

export const createSettings = (fields: Partial<Settings> = {}): Settings => ({
  goal: 'minutes',
  byDate: '',
  minutesADay: 20,
  newADay: 10,
  reviewsADay: 200,
  retention: 0.9,
  load: {},
  hasEvenLoad: true,
  ...fields,
})

export const createSettingsMessage = (one: Settings): SettingsMessage =>
  formatSettings({ ...DEFAULT_SETTINGS, ...one })

/** A preset steered by how long its day runs, which is the ordinary one. */
export const byMinutes: BudgetKeys = { new: '', reviews: '', minutes: 'minutes_a_day' }

export const createPresetDue = (fields: Partial<PresetCardsDue> = {}): PresetCardsDue => ({
  preset: 'Sanskrit.md',
  title: 'Sanskrit',
  decks: 1,
  cards: 30,
  pending: 0,
  reviewed: 0,
  reviewedNew: 0,
  reviewedReviews: 0,
  took: 0,
  new: 10,
  reviews: 200,
  minutes: 20,
  closes: byMinutes,
  stopsOn: StopReason.NOTHING,
  ...fields,
})

export const createVaultDue = (
  decks: readonly { deck: string; due: number; new: number }[],
  presets: readonly PresetCardsDue[] = [],
): VaultCardsDue => ({
  identity: { vault: '01A', name: 'Vault', path: '/vaults/01A' },
  isCounted: true,
  totals: { reviewCards: 0, due: 0, new: 0 },
  decks: decks.map((one) => ({
    deck: one.deck,
    reviewCards: 0,
    due: one.due,
    new: one.new,
    learned: 0,
    unbegun: 0,
  })),
  presets,
  unread: '',
  isIndexing: false,
})

export const createPresets = (
  by: Record<string, { path: string; title: string; settings: Settings; stopsOn?: StopReason }>,
): PresetsClient => ({
  async getVaultDeckPreset({ deck }) {
    const one = by[deck]
    if (!one) return {}
    return {
      preset: {
        path: one.path,
        title: one.title,
        settings: createSettingsMessage(one.settings),
        problems: [],
        stopsOn: one.stopsOn ?? StopReason.NOTHING,
      },
    }
  },
})
