/**
 * What the tooltip of the version chip says: the update that waits and the version that runs.
 */
import type { Update } from '../api/updater'
import { t } from '../lib/t'

export function getTooltip(version: string, update: Update): string {
  return t('update.tooltip', { version: update.version, current: version })
}
