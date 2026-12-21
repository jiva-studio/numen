/**
 * Pure label and detail formatting for the title-bar sync badge.
 */
import { WORDS as words } from '../../words'

const PHASE_LABELS: Readonly<Record<string, string>> = {
  waiting: words.statusWaiting,
  notSyncing: words.statusNotSyncing,
  conflict: words.statusProblem,
  paused: words.statusPaused,
  updatingKey: words.statusUpdatingKey,
}

/** Syncing and unknown phases map to the syncing and synced labels. */
export function getSyncBadgeLabel(phase: string): string {
  if (phase === 'syncing') return words.syncingLabel
  return PHASE_LABELS[phase] ?? words.syncedLabel
}

/** Formats the accessible status detail, including the reason when not syncing. */
export function getSyncBadgeDetail(phase: string, reason?: string): string {
  if (phase === 'syncing') return words.syncingDetail
  if (phase === 'notSyncing' && reason) return words.notSyncingDetail(reason)
  return PHASE_LABELS[phase] ?? words.syncedDetail
}
