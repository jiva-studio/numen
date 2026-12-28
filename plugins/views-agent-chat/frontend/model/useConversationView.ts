/**
 * The conversation another plugin mounts by its conversation capability: one conversation on the
 * connections it passed, answered by the agent and the model the person chooses among them, with the tool context and the vault it passed, stopped when the view is
 * taken away.
 */
import { onScopeDispose, ref } from 'vue'
import type { Paint } from '@numen/ui'
import type { conversationview } from '@numen/plugin-sdk/contracts'
import { useConversation } from '../thread'
import { createAgentList, useAgentChoice } from './agents'
import { t } from '../lib/t'

export function useConversationView(context: conversationview.Context, paint?: Paint) {
  const list = createAgentList(context.connections)
  const agents = useAgentChoice(context.connections, list)
  const conversation = useConversation({
    connections: context.connections,
    getPreferredRow: agents.getPreferredRow,
    conversation: `conversation:${crypto.randomUUID()}`,
    toolContext: context.toolContext,
    vault: context.vault,
    paint,
  })
  const question = ref('')

  const reloadAgents = () => {
    list.reload().catch(() => undefined)
  }
  const subscription = context.connections.onChange?.(reloadAgents)
  reloadAgents()

  const setQuestion = (text: string) => {
    question.value = text
  }

  const send = async (text: string) => {
    if (!text) return
    question.value = ''
    await conversation.ask(text)
  }

  onScopeDispose(() => {
    subscription?.dispose()
    conversation.stop()
  })

  return {
    agents,
    question,
    turns: conversation.turns,
    isAnswerPending: conversation.isAnswerPending,
    get placeholder() {
      return context.placeholder ?? t('chat.ask')
    },
    setQuestion,
    send,
    stop: conversation.stop,
  }
}
