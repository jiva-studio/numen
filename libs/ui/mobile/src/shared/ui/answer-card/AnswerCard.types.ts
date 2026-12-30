import type { Prose } from '@numen/ui'

/** A button under the card of an answer. The main one has the accent colour. */
export interface AnswerAction {
  readonly id: string
  readonly text: string
  readonly isMain?: boolean
}

/**
 * What the card of an answer is drawn from. `links` are the pieces of the text to draw as links, and `unresolved`
 * the addresses that open nothing.
 */
export interface AnswerCardProps {
  title: string
  text: string
  links?: InstanceType<typeof Prose>['$props']['links']
  unresolved?: readonly string[]
  step?: string
  isRunning?: boolean
  openLabel: string
  actions?: readonly AnswerAction[]
}
