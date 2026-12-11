import type { VNode } from 'vue'
import type { Position, Size } from '@/shared/lib/math/geometry'
import type { ListItem } from './rows'

/** The words of a list: `label` names it, `placeholder` is shown in the empty search field, `empty` is shown when nothing is found and `pending` while a search runs. */
export interface SearchableListWords {
  label: string
  placeholder?: string
  empty?: string
  pending?: string
}

export interface SearchableListProps {
  items: readonly ListItem[]
  words: SearchableListWords
  maxRows?: number
  isFiltered?: boolean
  isPending?: boolean
  hasAction?: boolean
  isQueryRequired?: boolean
  chosen?: readonly string[] | undefined
  from?: HTMLElement | null
}

interface SearchableListPlacement {
  at: Position
  asking?: number
  viewport?: Size | null
}

export interface SearchableListPopupProps {
  placement: SearchableListPlacement
}

export interface SearchableListSlots {
  /** What is drawn before the words of an item. */
  leading(props: { item: ListItem }): VNode[]
  /** What is drawn after the words of an item. */
  trailing(props: { item: ListItem }): VNode[]
  /** The action row that stands first, given the query as typed. */
  action(props: { query: string }): VNode[]
}
