/**
 * Pure label and detail formatting for the title-bar sync badge.
 */
import { t } from '../../lib/t'

const PHASE_LABELS: Readonly<Record<string, () => string>> = {
  waiting: () => t('status.waiting'),
  notSyncing: () => t('status.notSyncing'),
  conflict: () => t('status.problem'),
  paused: () => t('status.paused'),
  updatingKey: () => t('status.updatingKey'),
}

/** Syncing and unknown phases map to the syncing and synced labels. */
export function getSyncBadgeLabel(phase: string): string {
  if (phase === 'syncing') return t('badge.syncing')
  return PHASE_LABELS[phase]?.() ?? t('badge.synced')
}

/** Formats the accessible status detail, including the reason when not syncing. */
export function getSyncBadgeDetail(phase: string, reason?: string): string {
  if (phase === 'syncing') return t('badge.syncingDetail')
  if (phase === 'notSyncing' && reason) return t('badge.notSyncingDetail', { reason })
  return PHASE_LABELS[phase]?.() ?? t('badge.syncedDetail')
}
