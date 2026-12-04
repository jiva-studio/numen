/** The deck and card model tabs, each drawing its editor. */
import type { Presets } from '../lib/presets'
import type { Cards } from '../types'
import {
  useDeckTabs as useDeckTabsOf,
  createCardModelTabs as createCardModelTabsOf,
  type DeckTabsOptions,
  type CardModelTabsOptions,
} from '../card-files'
import { DeckTab, CardModelTab } from '../editor'

/** The deck tabs of a window, drawn by `DeckTab`. */
export const useDeckTabs = (
  cards: Cards,
  presets: Presets,
  options: Omit<DeckTabsOptions, 'component'>,
) => useDeckTabsOf(cards, presets, { ...options, component: DeckTab })

/** The card model tabs of a window, drawn by `CardModelTab`. */
export const createCardModelTabs = (
  cards: Cards,
  options: Omit<CardModelTabsOptions, 'component'>,
) => createCardModelTabsOf(cards, { ...options, component: CardModelTab })
