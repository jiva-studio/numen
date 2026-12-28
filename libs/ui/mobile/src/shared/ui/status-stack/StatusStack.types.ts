/**
 * One thing that does not work: its title, a quieter line, whether it stops something (alarm) or passes (caution), and
 * whether a tap opens nothing (`isStatic`). One that only tells of an event is `info`.
 */
export interface StackedStatus {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly tone: 'alarm' | 'caution' | 'info'
  readonly isStatic?: boolean
}
