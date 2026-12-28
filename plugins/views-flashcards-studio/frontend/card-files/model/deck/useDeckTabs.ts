/**
 * The tabs of the decks: a deck edited as a grid of cards.
 */
import { computed, type Component } from 'vue'
import { Layers } from '@lucide/vue'
import { formatErrorMessage, type BufferHost, type MessageWriter } from '@numen/plugin-sdk'
import type { Presets } from '../../../lib/presets'
import type { DeckTabState } from '../../../lib/tabs'
import type { Cards } from '../../../types'
import { createDeckCards, createDeckSections, type BufferDeck } from '../../lib/deck/deck'
import { openCardFile, type CardFile } from '../file/cardFile'
import { createCardFileKind } from '../file/cardFileKind'
import { createDeckFormat } from './deckFormat'
import { createDeckSchedule } from './deckSchedule'
import { createDeckTabActions } from './deckTabActions'
import { useDeckLists, type DeckLists } from './useDeckLists'

/** The word deck tabs are filed under. */
export const DECK = 'deck'

/** What the deck tabs of a window are made from. */
export interface DeckTabsOptions {
  readonly buffers: BufferHost
  readonly writeMessage?: MessageWriter | undefined
  readonly component: Component
}

interface DeckTabDeps {
  readonly file: CardFile<BufferDeck>
  readonly presets: Presets
  readonly lists: DeckLists
  readonly reportFailure: (error: unknown) => void
}

function createDeckTabState(id: string, deps: DeckTabDeps): DeckTabState {
  const { file, presets, lists, reportFailure } = deps
  const { buffer, isRead, title, content: deck, marks, errorMessage } = file.data
  const { scheduled, refresh, scheduleDeck } = createDeckSchedule(presets, {
    version: file.version,
    getPath: () => buffer.value.path,
    flush: file.actions.flush,
  })

  return {
    id,
    data: {
      buffer,
      isRead,
      title,
      deck,
      deckCards: computed(() => createDeckCards(deck.value, lists.summaries.value)),
      sections: computed(() => createDeckSections(deck.value)),
      cardModels: lists.cardModels,
      marks,
      errorMessage,
    },
    schedule: {
      scheduled,
      choices: lists.choices,
      setSchedule: (preset) => {
        scheduleDeck(preset).catch(reportFailure)
      },
      refresh,
    },
    actions: createDeckTabActions({
      getDeck: () => deck.value,
      updateDeck: file.edit,
      getCardModelChoices: () => lists.summaries.value,
    }),
    file: file.actions,
  }
}

export function useDeckTabs(cards: Cards, presets: Presets, options: DeckTabsOptions) {
  // Messages are dropped when the caller supplies no writer.
  const { buffers, writeMessage = () => undefined, component } = options
  const reportFailure = (error: unknown): void => writeMessage(formatErrorMessage(error), 'error')
  const lists = useDeckLists(cards, presets)
  const format = createDeckFormat(cards)

  const { kind, getOpenTabs } = createCardFileKind<DeckTabState>({
    kind: DECK,
    icon: Layers,
    component,
    openTab: (path, id) => {
      const file = openCardFile(path, { buffers, format })
      const tab = createDeckTabState(id, { file, presets, lists, reportFailure })
      Promise.all([lists.list(), tab.schedule.refresh()]).catch(reportFailure)
      return tab
    },
    onShow: () => {
      lists.listAgain().catch(reportFailure)
    },
    createFile: (folder, name) => cards.createDeck(name, folder),
  })

  /** Reads again what the open decks show of the other files of the vault: the card models and the presets. */
  const refresh = async (): Promise<void> => {
    const tabs = getOpenTabs()
    if (tabs.length === 0) return
    await Promise.all([lists.list(), ...tabs.map((tab) => tab.schedule.refresh())])
  }

  return { kind, refresh }
}
