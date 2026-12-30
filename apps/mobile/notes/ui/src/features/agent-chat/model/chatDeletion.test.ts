/**
 * A chat deleted while the agent answers in it, and an answer stopped by the switch of the AI services, from the chats
 * over an archive in memory to the calls of ConnectionCallService held in memory.
 */
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, onTestFinished, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { create, toBinary } from '@bufbuild/protobuf'
import { createCoreTransport } from '@numen/core-client/testing'
import { acp } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asValue } from '@numen/result'
import { browserClock } from '@numen/ui'
import { createAgentClients } from '@/shared/api/clients'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createAgentApi } from '../api/agent'
import { useChats } from './useChats'
import { useChatSubscription } from './useChatSubscription'

const CHUNK = toBinary(
  acp.TaskFrameSchema,
  create(acp.TaskFrameSchema, {
    update: { case: 'agentMessageChunk', value: { messageId: 'answer', text: 'Half' } },
  }),
)
const DONE = toBinary(
  acp.TaskDoneSchema,
  create(acp.TaskDoneSchema, { stopReason: acp.StopReason.END_TURN }),
)

function createHeldCore() {
  const tasks: { callId: string; release: () => void }[] = []
  const canceled: string[] = []
  const transport = createCoreTransport({
    connectionCalls: {
      call: async function* (request) {
        let release: () => void = () => undefined
        const hold = new Promise<void>((resolve) => (release = resolve))
        tasks.push({ callId: request.callId, release })
        yield { frame: { case: 'data' as const, value: CHUNK } }
        await hold
        yield { frame: { case: 'done' as const, value: DONE } }
      },
      cancelCall: (request) => {
        canceled.push(request.callId)
        tasks.find((task) => task.callId === request.callId)?.release()
        return {}
      },
    },
  })
  const agent = createAgentApi(createAgentClients(transport), () => Promise.resolve(undefined))
  return { agent, tasks, canceled }
}

function openChats(archive: chathistorytest.MemoryArchive) {
  const core = createHeldCore()
  let talk!: ReturnType<typeof useChats>
  const screen = mount(
    defineComponent({
      setup() {
        talk = useChats({
          history: archive,
          ask: core.agent.ask,
          undo: core.agent.undo,
          readRunReplies: () => Promise.resolve(new Map()),
          onRejected: () => undefined,
          now: 'Now',
          vaultId: 'garden',
          clock: browserClock,
          storage: createMemoryStorage(),
          getModel: async () => asValue({ connectionId: 'numen', value: 'local', title: 'Local' }),
        })
        useChatSubscription(archive, talk.archive!, {
          start: (run, delay) => window.setTimeout(run, delay),
          stop: (id) => window.clearTimeout(id),
        })
        return () => h('div')
      },
    }),
  )
  onTestFinished(() => screen.unmount())
  async function send(text: string): Promise<string> {
    const count = core.tasks.length
    talk.send(text, null)
    await vi.waitFor(() => expect(core.tasks).toHaveLength(count + 1))
    await vi.waitFor(() => expect(talk.answers.live.value?.turn.text).toBe('Half'))
    return talk.answers.live.value!.chatId
  }
  return { ...core, talk, send }
}

describe('a chat deleted while the agent answers', () => {
  it('cancels the task when it is deleted here, and leaves no card', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const chats = openChats(archive)
    const chatId = await chats.send('Turn the compost')

    await chats.talk.archive!.catalogue.deleteChat(chatId)
    await vi.waitFor(() => expect(chats.canceled).toEqual([chats.tasks[0]!.callId]))
    await flushPromises()

    expect(chats.talk.card.value).toBeNull()
    expect(chats.talk.answers.live.value).toBeNull()
    expect(chats.talk.chats.value).toEqual([])
    expect(chats.talk.archive!.catalogue.error.value).toBeNull()
  })

  it('cancels only the task of the chat deleted elsewhere', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const chats = openChats(archive)
    const deleted = await chats.send('Turn the compost')
    chats.talk.startChat()
    const kept = await chats.send('Order peas')

    await archive.deleteChat(deleted)
    await vi.waitFor(() => expect(chats.canceled).toEqual([chats.tasks[0]!.callId]))
    chats.tasks[1]!.release()
    await vi.waitFor(() => expect(archive.chats.get(kept)?.at(-1)?.status).toBe('completed'))

    expect(chats.canceled).toEqual([chats.tasks[0]!.callId])
    expect(chats.talk.card.value?.chatId).toBe(kept)
  })
})

describe('an answer stopped while the agent gives it', () => {
  it('cancels the task and keeps what the agent wrote', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const chats = openChats(archive)
    const chatId = await chats.send('Turn the compost')

    chats.talk.answers.stop()
    await vi.waitFor(() => expect(archive.chats.get(chatId)?.at(-1)?.status).toBe('stopped'))

    expect(chats.canceled).toEqual([chats.tasks[0]!.callId])
    expect(archive.chats.get(chatId)?.at(-1)?.text).toContain('Half')
    expect(chats.talk.answers.live.value).toBeNull()
  })
})
