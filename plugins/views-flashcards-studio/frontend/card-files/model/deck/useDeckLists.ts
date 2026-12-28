/** The card models a card may be cut by and the presets a deck may be put on, as the vault lists them. */
import { computed, shallowRef } from 'vue'
import { getFileName } from '@numen/plugin-sdk'
import type { PresetChoice, Presets } from '../../../lib/presets'
import type { Choice } from '../../../lib/tabs'
import { t } from '../../../lib/t'
import { areCardModelChoicesEqual, createCardModelChoices } from '../../lib/deck/deck'
import type { CardModelSummary, Cards } from '../../../types'

function useListing<Item>(
  load: () => Promise<readonly Item[]>,
  areEqual: (one: readonly Item[], other: readonly Item[]) => boolean,
) {
  const items = shallowRef<readonly Item[]>([])
  let hasFailed = false

  const list = async (): Promise<void> => {
    try {
      const listed = await load()
      hasFailed = false
      if (!areEqual(items.value, listed)) items.value = listed
    } catch {
      hasFailed = true
    }
  }

  const listAgain = async (): Promise<void> => {
    if (hasFailed) await list()
  }

  return { items, list, listAgain }
}

export function useDeckLists(cards: Pick<Cards, 'cardModels'>, presets: Pick<Presets, 'list'>) {
  const summaries = useListing<CardModelSummary>(
    async () => (await cards.cardModels()).cardModels,
    areCardModelChoicesEqual,
  )
  const listedPresets = useListing<PresetChoice>(
    () => presets.list(),
    () => false,
  )

  return {
    summaries: summaries.items,
    cardModels: computed(() => createCardModelChoices(summaries.items.value)),
    choices: computed<readonly Choice[]>(() => [
      { path: '', name: t('preset.defaults') },
      ...listedPresets.items.value.map((one) => ({
        path: one.path,
        name: one.title || getFileName(one.path),
      })),
    ]),
    list: async (): Promise<void> => {
      await Promise.all([summaries.list(), listedPresets.list()])
    },
    /** Lists again what the vault did not answer the last time. */
    listAgain: async (): Promise<void> => {
      await Promise.all([summaries.listAgain(), listedPresets.listAgain()])
    },
  }
}

export type DeckLists = ReturnType<typeof useDeckLists>
