import { describe, expect, it } from 'vitest'
import { StopReason } from '../../lib/stop'
import { DEFAULT_SETTINGS, formatSettings } from '../../lib/wire/settings'
import type { SettingsMessage } from '../../lib/wire/settings'
import { useVaultPresets } from './presets'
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

describe('which preset schedules each deck', () => {
  it('gathers the decks of one preset and counts them together', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
        'decks/Roots.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault([
        { deck: 'decks/Words.md', due: 12, new: 4 },
        { deck: 'decks/Roots.md', due: 6, new: 2 },
      ]),
      '2026-09-05',
    )

    expect(one.presets.value).toHaveLength(1)
    expect(one.presets.value[0]).toMatchObject({
      path: 'Sanskrit.md',
      name: 'Sanskrit',
      decks: ['decks/Words.md', 'decks/Roots.md'],
      cards: 24,
      paused: '',
    })
    expect(one.byDeck.value.get('decks/Roots.md')?.name).toBe('Sanskrit')
  })

  // What the day holds under a preset, and what it has already come to, are the
  // count of the vault's own.
  it('takes today from the count of the vault, budget and all', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault(
        [{ deck: 'decks/Words.md', due: 40, new: 9 }],
        [
          presetDue({
            cards: 49,
            pending: 49,
            reviewed: 6,
            took: 2.5,
            new: 5,
            reviews: 23,
            minutes: 10,
          }),
        ],
      ),
      '2026-09-05',
    )

    // What the day leaves is the count's own figure, printed currently and
    // never worked out again from the budget.
    expect(one.presets.value[0]).toMatchObject({
      cards: 49,
      budget: { new: 5, reviews: 23, minutes: 10 },
      reviewed: 6,
      took: 2.5,
    })
  })

  // The tile prints what pressing it will ask, so the count it is given is the
  // count it shows.
  it('asks for exactly what is due in its decks, over all of them', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
        'decks/Roots.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault([
        { deck: 'decks/Words.md', due: 30, new: 7 },
        { deck: 'decks/Roots.md', due: 8, new: 2 },
      ]),
      '2026-09-05',
    )

    expect(one.presets.value[0]?.cards).toBe(47)
  })

  it('calls a deck naming no preset scheduled by the defaults', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: '', title: '', settings: settings() },
      }),
    })

    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(one.presets.value[0]).toMatchObject({ path: '', name: 'Defaults', cards: 4 })
  })

  it('holds nothing of the day for a preset that schedules nothing, and says why', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': {
          path: 'Stopped.md',
          title: 'Stopped',
          settings: settings({ goal: 'retention', newADay: 0, reviewsADay: 0 }),
          stopsOn: StopReason.NO_CARDS,
        },
      }),
    })

    // A preset that schedules nothing schedules no cards, so the count holds no
    // card of its decks and the row states the reason.
    await one.read(vault([{ deck: 'decks/Words.md', due: 0, new: 0 }]), '2026-09-05')

    expect(one.presets.value[0]).toMatchObject({
      paused: 'no cards per day',
      cards: 0,
    })
  })

  // A build that cannot work the presets of a vault shows none, and the decks
  // stand as they did.
  it('shows no preset where none could be read', async () => {
    const one = useVaultPresets({
      presets: {
        getVaultDeckPreset: () => Promise.reject(new Error('unimplemented')),
      },
    })

    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(one.presets.value).toHaveLength(0)
    expect(one.byDeck.value.size).toBe(0)
  })

  // No deck answers for a preset nothing points at, so the count is the only
  // place it can come from.
  it('gives a preset no deck points at a row of its own', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: settings() },
      }),
    })

    await one.read(
      vault(
        [{ deck: 'decks/Words.md', due: 3, new: 1 }],
        [
          presetDue({ cards: 4, pending: 4 }),
          presetDue({
            preset: 'Empty.md',
            title: 'Empty',
            decks: 0,
            cards: 0,
            new: 0,
            reviews: 0,
            minutes: 0,
            closes: CLOSES_NOTHING,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value).toHaveLength(2)
    expect(one.presets.value[1]).toMatchObject({
      path: 'Empty.md',
      name: 'Empty',
      settings: null,
      decks: [],
      cards: 0,
      reviewed: 0,
      paused: '',
    })
    // Nothing points at it, so no deck is scheduled by it.
    expect(one.byDeck.value.get('decks/Words.md')?.name).toBe('Sanskrit')
    expect(one.byDeck.value.size).toBe(1)
  })

  // A preset no deck references has no settings, so the count's own verdict is the
  // only source of the reason it schedules nothing.
  it('says why a preset no deck points at schedules nothing', async () => {
    const one = useVaultPresets({ presets: createPresets({}) })

    await one.read(
      vault(
        [],
        [
          presetDue({ preset: 'Empty.md', title: 'Empty', decks: 0, cards: 0 }),
          presetDue({
            preset: 'Quiet.md',
            title: 'Quiet',
            decks: 0,
            cards: 0,
            stopsOn: StopReason.NO_MINUTES,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[0]).toMatchObject({ path: 'Empty.md', paused: '' })
    expect(one.presets.value[1]).toMatchObject({
      path: 'Quiet.md',
      paused: 'no time budget',
    })
  })

  // An empty deck has no cards due, so no deck references the preset it names and
  // the count is the only source of that row.
  it('gives a preset whose only deck is empty a row of its own', async () => {
    const one = useVaultPresets({ presets: createPresets({}) })

    await one.read(
      vault(
        [],
        [
          presetDue({
            preset: 'Empty.md',
            title: 'Empty',
            cards: 0,
            new: 0,
            reviews: 0,
            minutes: 0,
            closes: CLOSES_NOTHING,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value).toHaveLength(1)
    expect(one.presets.value[0]).toMatchObject({ path: 'Empty.md', named: 1, reviewCards: 0 })
  })

  it('names a preset the count could not name after its file', async () => {
    const one = useVaultPresets({ presets: createPresets({}) })

    await one.read(
      vault(
        [],
        [
          presetDue({
            preset: 'goals/Empty.md',
            title: '',
            decks: 0,
            cards: 0,
            new: 0,
            reviews: 0,
            minutes: 0,
            closes: CLOSES_NOTHING,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[0]).toMatchObject({ path: 'goals/Empty.md', name: 'Empty' })
  })

  // The count answered for the preset with its own figures, and a tile built
  // at nothing beside them is a day drawn as unbegun.
  it('draws a preset it could not read from the figures the count gave', async () => {
    const one = useVaultPresets({
      presets: { getVaultDeckPreset: async () => ({ error: ErrorCode.NOT_FOUND }) },
    })

    await one.read(
      vault(
        [{ deck: 'decks/Words.md', due: 20, new: 2 }],
        [
          presetDue({
            cards: 40,
            pending: 22,
            reviewed: 6,
            took: 12,
            new: 0,
            reviews: 0,
            minutes: 20,
          }),
        ],
      ),
      '2026-09-05',
    )

    expect(one.presets.value[0]).toMatchObject({
      cards: 22,
      reviewed: 6,
      took: 12,
      budget: { new: 0, reviews: 0, minutes: 20 },
      closes: byMinutes,
    })
  })

  it('says why a preset it could not read has no settings', async () => {
    const one = useVaultPresets({
      presets: { getVaultDeckPreset: async () => ({ error: ErrorCode.NOT_FOUND }) },
    })

    await one.read(
      vault([{ deck: 'decks/Words.md', due: 20, new: 2 }], [presetDue()]),
      '2026-09-05',
    )

    expect(one.presets.value[0]?.wrong).toBe('note not in the vault')
  })

  it('says nothing is wrong with a preset no deck of this vault answered for', async () => {
    const one = useVaultPresets({ presets: createPresets({}) })

    await one.read(vault([], [presetDue()]), '2026-09-05')

    expect(one.presets.value[0]?.wrong).toBe('')
  })

  // Errors in the file are resolved in the editor, and this window reports that
  // there is something to resolve.
  it('carries what was wrong in a preset it did read, once for all its decks', async () => {
    const one = useVaultPresets({
      presets: {
        async getVaultDeckPreset() {
          return {
            preset: {
              path: 'Sanskrit.md',
              title: 'Sanskrit',
              settings: createSettingsMessage(settings()),
              problems: ['`new_a_day` is not a number'],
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

    expect(one.presets.value[0]?.wrong).toBe('`new_a_day` is not a number')
  })

  // A build whose count answers no preset leaves what the day holds to the
  // settings the preset itself was read with.
  it('falls back to the settings for what the day holds', async () => {
    const one = useVaultPresets({
      presets: createPresets({
        'decks/Words.md': {
          path: 'Sanskrit.md',
          title: 'Sanskrit',
          settings: settings({ newADay: 7, reviewsADay: 33, minutesADay: 12 }),
        },
      }),
    })

    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(one.presets.value[0]?.budget).toStrictEqual({ new: 7, reviews: 33, minutes: 12 })
  })

  // A user who navigates away while the presets of the previous vault are still
  // being requested receives nothing from that vault.
  it('holds no preset of a vault left while its presets were being requested', async () => {
    let answer: () => void = () => undefined
    const request = new Promise<void>((then) => {
      answer = then
    })
    const one = useVaultPresets({
      presets: {
        async getVaultDeckPreset() {
          await request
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
      },
    })

    const readText = one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')
    one.forget()
    answer()
    await readText

    expect(one.presets.value).toHaveLength(0)
  })

  it('holds no preset for a vault a person has left', async () => {
    const one = useVaultPresets({ presets: createPresets({}) })

    await one.read(vault([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')
    one.forget()

    expect(one.presets.value).toHaveLength(0)
    expect(one.of.value).toBe('')
  })
})
