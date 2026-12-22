import type { Hue } from '../initial-avatar'
import type { Component, FunctionalComponent, VNode } from 'vue'

/**
 * One item of an action sheet: its words, a quieter line where its meaning is not plain, `alarm` when it removes
 * something, and, for a thing that is not on the device yet, `isAway`.
 */
export interface SheetAction {
  readonly id: string
  readonly text: string
  readonly detail?: string
  readonly tone?: 'alarm'
  readonly isAway?: boolean
}

/** A seldom used action at the foot of a menu sheet: an icon and its words. */
export interface SheetFootAction {
  readonly id: string
  readonly text: string
  readonly icon: Component
  readonly testId?: string
}

/** What an action sheet is given; see ActionSheet for how each part is drawn. */
export interface ActionSheetProps {
  title: string
  items: readonly SheetAction[]
  cancelLabel?: string
  detail?: string
  current?: string | null
  doneLabel?: string
  doneTone?: 'alarm' | undefined
  isMenu?: boolean
  currentLabel?: string
  awayLabel?: string
  footActions?: readonly SheetFootAction[]
}

/**
 * A thing a menu sheet offers to choose, drawn as an avatar with its initial, a name and a quieter line. The current
 * one carries a mark; one that is not on the device yet has an outlined avatar and a download mark.
 */
export interface SheetChoice {
  readonly id: string
  readonly name: string
  readonly meta?: string
  readonly initial: string
  readonly hue: Hue
  readonly isCurrent?: boolean
  readonly isAway?: boolean
}

/** A group of choices under a heading. */
export interface SheetSection {
  readonly id: string
  readonly title: string
  readonly choices: readonly SheetChoice[]
}

/** What the caller draws at the start of an item, given the item. */
export type SheetLead = FunctionalComponent<{ item: SheetAction }>

/**
 * What the caller draws in an action sheet: under the title (a preview, a field), at the start of each item, and after
 * the foot actions.
 */
export interface ActionSheetSlots {
  default?(): VNode[]
  lead?(props: { item: SheetAction }): VNode[]
  'foot-end'?(): VNode[]
}
