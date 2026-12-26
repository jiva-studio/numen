/**
 * A chat deleted while the agent answers in it, from tabs over one archive in memory to the connection of
 * the agent.
 */
import { effectScope } from 'vue'
import { describe, expect, it, onTestFinished, vi } from 'vitest'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { createAgentConnections, say } from '../fixtures'
import { useConversation } from '../thread'
import { WORDS } from '../words'
import { useAgentHistory } from './useAgentHistory'

const soil = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
const seeds = 'b1cd09fa-615a-4b49-9df5-78d885bfb912'

function openTab(api: chathistorytest.MemoryArchive, chatId: string) {
  let release: () => void = () => undefined
  const hold = new Promise<void>((resolve) => (release = resolve))
  const agent = createAgentConnections({ frames: [say('Half')], hold })
  const scope = effectScope()
  onTestFinished(() => scope.stop())
  const tab = scope.run(() => {
    const conversation = useConversation({
      connections: agent.host,
      words: WORDS,
      conversation: chatId,
      reserve: (question) => history.session.reserve(question),
      paint: (draw) => draw(),
    })
    const history = useAgentHistory(
      {
        api,
        chatId,
        search: async () => ({ ok: true, value: [] }),
        open: async () => undefined,
        start: async () => undefined,
        close: () => undefined,
      },
      conversation,
      null,
    )
    return { conversation, history }
  })!
  return {
    ...tab,
    release,
    getSignal: () => agent.calls.at(-1)?.options?.signal,
    listTexts: () => tab.conversation.turns.value.map((turn) => turn.text),
    async ask(question: string) {
      await tab.history.session.restore(
        { chatId, isArchived: false, question: '', turns: [], model: null },
        chatId,
      )
      const asked = tab.conversation.ask(question)
      await vi.waitFor(() => expect(this.listTexts()).toContain('Half'))
      return { asked }
    },
  }
}

describe('a chat deleted while the agent answers', () => {
  it('stops the task of that chat and saves nothing more of it', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const tab = openTab(archive, soil)
    const { asked } = await tab.ask('Turn the compost')

    await archive.deleteChat(soil)
    await vi.waitFor(() => expect(tab.getSignal()?.aborted).toBe(true))
    await asked

    expect(tab.listTexts()).toEqual(['Turn the compost', 'Half'])
    expect(archive.chats.has(soil)).toBe(false)
  })

  it('leaves the answer of another chat running', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const deleted = openTab(archive, soil)
    const kept = openTab(archive, seeds)
    const first = await deleted.ask('Turn the compost')
    const second = await kept.ask('Order peas')

    await archive.deleteChat(soil)
    await first.asked
    expect(kept.getSignal()?.aborted).toBe(false)
    kept.release()
    await second.asked

    expect(archive.chats.get(seeds)?.at(-1)?.status).toBe('completed')
  })
})
