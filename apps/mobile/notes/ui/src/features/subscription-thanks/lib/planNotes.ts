import { formatBytes } from '@numen/ui'
import type { SubscriptionPlan } from '@/entities/subscription'
import { t } from '@/shared/lib/t'

/** The plan the thanks name, and what it gives. */
export type BoughtPlan = Pick<SubscriptionPlan, 'name' | 'quotaBytes' | 'usageMultiple'>

/** What a plan gives as a note connected to it; `x` and `y` are percents of the plex, whose middle is the mark of Numen. */
export interface PlanNote {
  readonly id: string
  readonly text: string
  readonly relation: 'parent' | 'child' | 'jump' | 'sibling'
  readonly x: number
  readonly y: number
}

/** The notes on the sides the plex gives their relations. */
export function getPlanNotes(plan: BoughtPlan): readonly PlanNote[] {
  const hasUsage = plan.usageMultiple > 0
  return [
    { id: 'devices', text: t('thanks.allDevices'), relation: 'parent', x: 64, y: 6 },
    { id: 'agent', text: t('thanks.numenAgent'), relation: 'jump', x: 20, y: 23 },
    { id: 'dictation', text: t('thanks.dictation'), relation: 'sibling', x: 82, y: 73 },
    { id: 'storage', text: formatBytes(plan.quotaBytes), relation: 'child', x: hasUsage ? 20 : 45, y: 81 },
    ...(hasUsage
      ? [{ id: 'usage', text: t('thanks.usage', { multiple: plan.usageMultiple }), relation: 'child', x: 51, y: 95 } as const]
      : []),
  ]
}

/** The line from the mark to the note, leaving both upright. */
export function getEdgePath({ x, y }: Pick<PlanNote, 'x' | 'y'>): string {
  const middle = (50 + y) / 2
  return `M50 50C50 ${String(middle)} ${String(x)} ${String(middle)} ${String(x)} ${String(y)}`
}
