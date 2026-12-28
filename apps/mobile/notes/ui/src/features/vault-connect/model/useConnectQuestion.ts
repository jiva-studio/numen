import { ref } from 'vue'
import type { ConnectRequest } from '@/entities/synced-vault'
import { t } from '@/shared/lib/t'

/**
 * Asks before a vault whose notes differ from the synced vault is connected. `ask` holds the request and sets
 * `question`; `confirm` passes the held request to `connect` once, and `cancel` drops it.
 */
export function useConnectQuestion(connect: (request: ConnectRequest) => Promise<void>) {
  const question = ref('')
  let asked: ConnectRequest | undefined

  function ask(request: ConnectRequest, differCount: number): void {
    asked = request
    question.value = t('sync.notesDiffer', { count: differCount })
  }

  async function confirm(): Promise<void> {
    const request = asked
    if (request === undefined) return
    cancel()
    await connect(request)
  }

  function cancel(): void {
    asked = undefined
    question.value = ''
  }

  return { question, ask, confirm, cancel }
}
