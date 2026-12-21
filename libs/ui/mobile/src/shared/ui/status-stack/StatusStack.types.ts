/** One thing that does not work: its title, a quieter line, and whether it stops something (alarm) or passes (caution). */
export interface StackedStatus {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly tone: 'alarm' | 'caution'
}
