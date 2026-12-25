import { computed, ref, shallowRef } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { createRetentionApi, type RetentionClient } from '../api/retention'
import { findPolicy, getPolicyId } from '../lib/periods'
import { WORDS } from '../words'

/**
 * How long chats are kept on this device. A period that deletes chats waits in `preview` for `apply` or `cancel`; one
 * that deletes none is saved at once. `choice` stays the period in force until another one is saved.
 */
export function useRetention(api: RetentionClient = createRetentionApi()) {
  const policy = shallowRef<chathistory.RetentionPolicy>()
  const preview = shallowRef<chathistory.RetentionPreview>()
  const problem = ref('')
  const choice = computed(() => (policy.value ? getPolicyId(policy.value) : ''))
  let isBusy = false

  async function run(action: () => Promise<void>): Promise<void> {
    if (isBusy) return
    isBusy = true
    problem.value = ''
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
    problem.value = WORDS.notSaved(saved.error.message)
    // The backend can store the period and then fail to delete the expired chats.
    const current = await api.getRetention()
    if (current.ok) policy.value = current.value
  }

  const load = (): Promise<void> =>
    run(async () => {
      const loaded = await api.getRetention()
      if (loaded.ok) policy.value = loaded.value
      else problem.value = WORDS.notLoaded(loaded.error.message)
    })

  async function choose(id: string): Promise<void> {
    const next = findPolicy(id)
    if (!next || id === choice.value) return
    await run(async () => {
      const counted = await api.previewRetention(next)
      if (!counted.ok) problem.value = WORDS.countIncomplete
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
