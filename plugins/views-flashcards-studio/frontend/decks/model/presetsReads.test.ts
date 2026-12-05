import { describe, expect, it } from 'vitest'
import { StopReason } from '../../lib/stop'
import { DEFAULT_SETTINGS, formatSettings } from '../../lib/wire/settings'
import type { SettingsMessage } from '../../lib/wire/settings'
import { useVaultPresets } from './presets'
import { PRESET_UNREADABLE_MESSAGE } from '../api/presets'
import type { PresetsClient } from '../api/presets'
import { CLOSES_NOTHING } from '../lib/types'
import type { Settings } from '../lib/types'
import type { BudgetKeys, PresetCardsDue, VaultCardsDue } from '../lib/vault/types'
import { ErrorCode } from '../../lib/wire/notes'

const settings = (fields: Partial<Settings> = {}): Settings => ({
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

const createSettingsMessage = (one: Settings): SettingsMessage =>
  formatSettings({ ...DEFAULT_SETTINGS, ...one })

/** A preset steered by how long its day runs, which is the ordinary one. */
const byMinutes: BudgetKeys = { new: '', reviews: '', minutes: 'minutes_a_day' }

/** A preset steered by counts of cards, where the counts close the day. */
const byCounts: BudgetKeys = { new: 'new_a_day', reviews: 'reviews_a_day', minutes: '' }

const presetDue = (fields: Partial<PresetCardsDue> = {}): PresetCardsDue => ({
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

const vault = (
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

const createPresets = (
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

// Why a preset schedules nothing is the core's verdict, rendered here in words.
// Two of the reasons name a day: the day the goal targets, which the settings
// carry, and the current day of the week.

describe('every question about a preset', () => {
  it('names the vault it is about', async () => {
    const named: string[] = []
    const answers = createPresets({
      'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
    })
    const one = useVaultPresets({
      presets: {
        ...answers,
        async getVaultDeckPreset(say) {
          named.push(say.vault)
          return answers.getVaultDeckPreset(say)
        },
      },
    })

    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(named).toEqual(['01A'])
  })
})

const createFailingPresets = (
  failing: Record<string, ErrorCode>,
  by: Parameters<typeof createPresets>[0] = {},
): PresetsClient => {
  const answers = createPresets(by)
  return {
    async getVaultDeckPreset(say) {
      const error = failing[say.deck]
      if (error !== undefined) return { error }
      return answers.getVaultDeckPreset(say)
    },
  }
}

describe('what a preset read from its decks carries of the count', () => {
  it('takes how many decks name it, its review cards and its answers from the count', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault(
        [{ deck: 'decks/Words.md', due: 3, new: 1 }],
        [
          presetDue({
            decks: 3,
            cards: 55,
            closes: byCounts,
            reviewed: 13,
            reviewedNew: 4,
            reviewedReviews: 9,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[0]).toMatchObject({
      named: 3,
      reviewCards: 55,
      closes: byCounts,
      reviewedNew: 4,
      reviewedReviews: 9,
    })
  })

  it('relies on its own decks and on nothing answered where the count names it not', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
        'decks/Roots.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault([
        { deck: 'decks/Words.md', due: 3, new: 1 },
        { deck: 'decks/Roots.md', due: 2, new: 0 },
      ]),
      '2026-09-05',
    )

    expect(one.presets.value[0]).toMatchObject({
      named: 2,
      reviewCards: 0,
      closes: CLOSES_NOTHING,
      reviewedNew: 0,
      reviewedReviews: 0,
    })
  })

  it('says each thing wrong in the file once, the distinct ones apart', async () => {
    const response: Record<string, string> = {
      'decks/Words.md': '`new_a_day` is not a number',
      'decks/Roots.md': '`load` names no day',
    }
    const one = useVaultPresets({
      presets: {
        async getVaultDeckPreset({ deck }) {
          return {
            preset: {
              path: 'Sanskrit.md',
              title: 'Sanskrit',
              settings: createSettingsMessage(settings()),
              problems: [response[deck] ?? ''],
              stopsOn: StopReason.NOTHING,
            },
          }
        },
      },
    })

    await one.read(
      vault([
        { deck: 'decks/Words.md', due: 3, new: 1 },
        { deck: 'decks/Roots.md', due: 2, new: 0 },
      ]),
      '2026-09-05',
    )

    expect(one.presets.value[0]?.wrong).toBe('`new_a_day` is not a number; `load` names no day')
  })
})

describe('what is wrong with a preset no deck answered for', () => {
  it('is the error the decks that failed gave, whatever the decks that read gave', async () => {
    const one = useVaultPresets({
      presets: createFailingPresets(
        { 'decks/Roots.md': ErrorCode.NOT_FOUND },
        { 'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() } },
      ),
    })

    await one.read(
      vault(
        [
          { deck: 'decks/Words.md', due: 3, new: 1 },
          { deck: 'decks/Roots.md', due: 2, new: 0 },
        ],
        [presetDue(), presetDue({ preset: 'Latin.md', title: 'Latin' })],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[1]).toMatchObject({
      path: 'Latin.md',
      wrong: 'note not in the vault',
    })
  })

  it('is no one of the errors where the decks gave several', async () => {
    const one = useVaultPresets({
      presets: createFailingPresets({
        'decks/Words.md': ErrorCode.NOT_FOUND,
        'decks/Roots.md': ErrorCode.NOT_A_NOTE,
      }),
    })

    await one.read(
      vault(
        [
          { deck: 'decks/Words.md', due: 3, new: 1 },
          { deck: 'decks/Roots.md', due: 2, new: 0 },
        ],
        [presetDue({ decks: 2 })],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[0]?.wrong).toBe(PRESET_UNREADABLE_MESSAGE)
  })

  it('is nothing for a preset no deck names, whatever the other decks gave', async () => {
    const one = useVaultPresets({
      presets: createFailingPresets({ 'decks/Words.md': ErrorCode.NOT_FOUND }),
    })

    await one.read(
      vault(
        [{ deck: 'decks/Words.md', due: 3, new: 1 }],
        [presetDue(), presetDue({ preset: 'Empty.md', title: 'Empty', decks: 0, cards: 0 })],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[1]).toMatchObject({ path: 'Empty.md', wrong: '' })
  })
})

describe('what is known of the presets of a vault', () => {
  /** An application that answers only once it is released, with the same preset for every deck. */
  const createBlockedPresets = () => {
    let release: () => void = () => undefined
    let gate = Promise.resolve()
    const client: PresetsClient = {
      async getVaultDeckPreset() {
        await gate
        return {
          preset: {
            path: 'Sanskrit.md',
            title: 'Sanskrit',
            settings: createSettingsMessage(settings()),
            problems: [],
            stopsOn: StopReason.NOTHING,
          },
        }
      },
    }
    const hold = () => {
      gate = new Promise<void>((then) => {
        release = then
      })
    }
    return { client, hold, release: () => release() }
  }

  const other = (): VaultCardsDue => ({
    ...vault([{ deck: 'decks/Roots.md', due: 1, new: 0 }]),
    identity: { vault: '01B', name: 'Vault', path: '/vaults/01B' },
  })

  it('is known once a reading has run', async () => {
    const one = useVaultPresets({ presets: createBlockedPresets().client })

    expect(one.known.value).toBe(false)
    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(one.known.value).toBe(true)
  })

  it('stays known while the same vault is read again', async () => {
    const target = createBlockedPresets()
    const one = useVaultPresets({ presets: target.client })
    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    target.hold()
    const readText = one.read(vault([{ deck: 'decks/Words.md', due: 2, new: 1 }]), '2026-09-05')

    expect(one.known.value).toBe(true)
    target.release()
    await readText
    expect(one.known.value).toBe(true)
  })

  it('is unknown for another vault until its own reading has run', async () => {
    const target = createBlockedPresets()
    const one = useVaultPresets({ presets: target.client })
    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    target.hold()
    const readText = one.read(other(), '2026-09-05')

    expect(one.known.value).toBe(false)
    expect(one.of.value).toBe('01B')
    target.release()
    await readText
    expect(one.known.value).toBe(true)
  })

  it('holds nothing once it is read for no vault at all', async () => {
    const one = useVaultPresets({ presets: createBlockedPresets().client })
    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    await one.read(null, '2026-09-05')

    expect(one.presets.value).toHaveLength(0)
    expect(one.of.value).toBe('')
    expect(one.known.value).toBe(false)
  })
})
