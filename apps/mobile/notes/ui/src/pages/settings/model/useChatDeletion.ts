import { shallowRef } from 'vue'
import type { ChatSettingsApi, VaultChats } from '@/features/agent-chat'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/** The deletion of the chats of the open vault: `asked` is what the person confirms. A failure goes to `onFailure`. */
export function useChatDeletion(api: ChatSettingsApi, onFailure: (failure: ActionFailure) => void) {
  const reportFailed = createFailureReporter(onFailure)
  const asked = shallowRef<VaultChats>()
  let isBusy = false

  async function run(action: () => Promise<void>): Promise<void> {
    if (isBusy) return
    isBusy = true
    try {
      await action()
    } finally {
      isBusy = false
    }
  }

  const ask = (): Promise<void> =>
    run(async () => {
      const counted = await api.countVaultChats()
      if (counted.ok) asked.value = counted.value
      else reportFailed(t('settings.chats.notDeleted'), counted.error)
    })

  async function remove(): Promise<void> {
    const confirmed = asked.value
    asked.value = undefined
    if (!confirmed) return
    await run(async () => {
      const removed = await api.deleteVaultChats(confirmed.vault.id)
      if (!removed.ok) reportFailed(t('settings.chats.notDeleted'), removed.error)
    })
  }

  function cancel(): void {
    asked.value = undefined
  }

  return { asked, ask, remove, cancel }
}
