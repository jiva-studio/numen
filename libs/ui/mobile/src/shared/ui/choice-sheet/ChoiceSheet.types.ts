import type { Hue } from '../initial-avatar'

/**
 * One thing a sheet offers to choose, drawn as an avatar with its initial, a
 * name and a quieter line. The current one carries a mark; one that is not on
 * the device yet has an outlined avatar and a download mark.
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
