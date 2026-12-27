import { describe, expect, it } from 'vitest'
import { StopReason } from '../../lib/stop'
import { ErrorCode } from '../../lib/wire/notes'
import { PRESET_UNREADABLE_MESSAGE, type PresetsClient } from '../api/presets'
import {
  createPresetDue,
  createPresets,
  createSettings,
  createSettingsMessage,
  createVaultDue,
} from '../fixtures/presets'
import { CLOSES_NOTHING } from '../lib/types'
import type { BudgetKeys, VaultCardsDue } from '../lib/vault/types'
import { useVaultPresets } from './presets'

/** A preset steered by counts of cards, where the counts close the day. */
const byCounts: BudgetKeys = { new: 'new_a_day', reviews: 'reviews_a_day', minutes: '' }

describe('every question about a preset', () => {
  it('names the vault it is about', async () => {
    const named: string[] = []
    const answers = createPresets({
      'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: createSettings() },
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

    await one.read(createVaultDue([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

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
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: createSettings() },
      }),
    })

    await one.read(
      createVaultDue(
        [{ deck: 'decks/Words.md', due: 3, new: 1 }],
        [
          createPresetDue({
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
        'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: createSettings() },
        'decks/Roots.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: createSettings() },
      }),
    })

    await one.read(
      createVaultDue([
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
              settings: createSettingsMessage(createSettings()),
              problems: [response[deck] ?? ''],
              stopsOn: StopReason.NOTHING,
            },
          }
        },
      },
    })

    await one.read(
      createVaultDue([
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
        {
          'decks/Words.md': { path: 'Sanskrit.md', title: 'Sanskrit', settings: createSettings() },
        },
      ),
    })

    await one.read(
      createVaultDue(
        [
          { deck: 'decks/Words.md', due: 3, new: 1 },
          { deck: 'decks/Roots.md', due: 2, new: 0 },
        ],
        [createPresetDue(), createPresetDue({ preset: 'Latin.md', title: 'Latin' })],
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
      createVaultDue(
        [
          { deck: 'decks/Words.md', due: 3, new: 1 },
          { deck: 'decks/Roots.md', due: 2, new: 0 },
        ],
        [createPresetDue({ decks: 2 })],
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
      createVaultDue(
        [{ deck: 'decks/Words.md', due: 3, new: 1 }],
        [
          createPresetDue(),
          createPresetDue({ preset: 'Empty.md', title: 'Empty', decks: 0, cards: 0 }),
        ],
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
            settings: createSettingsMessage(createSettings()),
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
    ...createVaultDue([{ deck: 'decks/Roots.md', due: 1, new: 0 }]),
    identity: { vault: '01B', name: 'Vault', path: '/vaults/01B' },
  })

  it('is known once a reading has run', async () => {
    const one = useVaultPresets({ presets: createBlockedPresets().client })

    expect(one.known.value).toBe(false)
    await one.read(createVaultDue([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    expect(one.known.value).toBe(true)
  })

  it('stays known while the same vault is read again', async () => {
    const target = createBlockedPresets()
    const one = useVaultPresets({ presets: target.client })
    await one.read(createVaultDue([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    target.hold()
    const readText = one.read(
      createVaultDue([{ deck: 'decks/Words.md', due: 2, new: 1 }]),
      '2026-09-05',
    )

    expect(one.known.value).toBe(true)
    target.release()
    await readText
    expect(one.known.value).toBe(true)
  })

  it('is unknown for another vault until its own reading has run', async () => {
    const target = createBlockedPresets()
    const one = useVaultPresets({ presets: target.client })
    await one.read(createVaultDue([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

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
    await one.read(createVaultDue([{ deck: 'decks/Words.md', due: 3, new: 1 }]), '2026-09-05')

    await one.read(null, '2026-09-05')

    expect(one.presets.value).toHaveLength(0)
    expect(one.of.value).toBe('')
    expect(one.known.value).toBe(false)
  })
})
