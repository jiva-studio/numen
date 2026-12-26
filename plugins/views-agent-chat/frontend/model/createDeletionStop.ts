import { watch, type Ref } from 'vue'
import { asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { ChatRun, Conversation } from '../thread'

type Reserve = (question: string) => Promise<Result<ChatRun | undefined, chathistory.HistoryError>>

/**
 * Stops the answer of a tab once its chat is deleted: here, in another window or by the storage period.
 * Each reading of the chat list checks the chat of the running answer. It wraps the reservation of a
 * question: the run of a deleted chat saves nothing.
 */
export function createDeletionStop(
  api: Pick<chathistory.ChatHistoryApi, 'getMessages'>,
  rows: Readonly<Ref<readonly chathistory.ChatSummary[]>>,
  conversation: Pick<Conversation, 'stop'>,
) {
  let running: { readonly chatId: string; isDeleted: boolean } | undefined

  async function stopIfDeleted() {
    const checked = running
    if (!checked) return
    const page = await api.getMessages({ chatId: checked.chatId, limit: 1 })
    if (page.ok || page.error.code !== 'not_found' || checked !== running) return
    checked.isDeleted = true
    conversation.stop()
  }

  watch(rows, stopIfDeleted)

  function follow(run: ChatRun): ChatRun {
    const started = { chatId: run.chatId, isDeleted: false }
    running = started
    return {
      ...run,
      finish: async (status, error) => {
        if (running === started) running = undefined
        return started.isDeleted ? asValue(undefined) : run.finish(status, error)
      },
    }
  }
  return (reserve: Reserve): Reserve =>
    async (question) => {
      const reserved = await reserve(question)
      return reserved.ok && reserved.value ? asValue(follow(reserved.value)) : reserved
    }
}
