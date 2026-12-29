import { shallowRef } from 'vue'
import type { HistoryDataApi } from '@/features/history-data'
import type { Vault } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * The deletion of the history of the open vault: `asked` is the vault the person confirms it for. A failure goes to
 * `onFailure`.
 */
export function useHistoryDeletion(
  api: HistoryDataApi,
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  const asked = shallowRef<Vault>()

  async function ask(): Promise<void> {
    const open = await api.getOpenVault()
    if (open.ok) asked.value = open.value
    else reportFailed(t('settings.history.notDeleted'), open.error)
  }

  async function remove(): Promise<void> {
    const confirmed = asked.value
    asked.value = undefined
    if (!confirmed) return
    const removed = await api.deleteHistory(confirmed.id)
    if (!removed.ok) reportFailed(t('settings.history.notDeleted'), removed.error)
  }

  function cancel(): void {
    asked.value = undefined
  }

  return { asked, ask, remove, cancel }
}
