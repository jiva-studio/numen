import { computed, ref, shallowRef } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { ChatSettingsApi } from '@/features/agent-chat'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { findPolicy, getPolicyId } from '../lib/chatPeriods'

/**
 * How long the chats of the open vault are kept. A period that deletes chats waits in `preview` for `apply` or
 * `cancel`; one that deletes none is saved at once. `choice` stays the period in force until another one is saved.
 * `problem` is why the setting was not read; a period that was not saved is reported to `onFailure`.
 */
export function useChatRetention(
  api: ChatSettingsApi['retention'],
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  const policy = shallowRef<chathistory.RetentionPolicy>()
  const preview = shallowRef<chathistory.RetentionPreview>()
  const problem = ref('')
  const choice = computed(() => (policy.value ? getPolicyId(policy.value) : ''))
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

  async function save(token: string): Promise<void> {
    const saved = await api.confirmRetention(token)
    if (saved.ok) {
      policy.value = saved.value
      return
    }
    reportFailed(t('settings.notSaved'), saved.error.message)
    // The core can store the period and then fail to delete the expired chats.
    const current = await api.getRetention()
    if (current.ok) policy.value = current.value
  }

  async function load(): Promise<void> {
    const loaded = await api.getRetention()
    if (loaded.ok) policy.value = loaded.value
    problem.value = loaded.ok ? '' : t('settings.notLoaded', { reason: loaded.error.message })
  }

  async function choose(id: string): Promise<void> {
    const next = findPolicy(id)
    if (!next || id === choice.value) return
    await run(async () => {
      const counted = await api.previewRetention(next)
      if (!counted.ok) reportFailed(t('settings.notSaved'), counted.error.message)
      else if (counted.value.affectedCount > 0) preview.value = counted.value
      else await save(counted.value.token)
    })
  }

  async function apply(): Promise<void> {
    const confirmed = preview.value
    preview.value = undefined
    if (confirmed) await run(() => save(confirmed.token))
  }

  function cancel(): void {
    preview.value = undefined
  }

  return { choice, preview, problem, load, choose, apply, cancel }
}
