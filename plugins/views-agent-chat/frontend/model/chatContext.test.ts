/**
 * The earlier messages in the request of a question, from a tab over an archive in memory to the connection
 * of the agent. The page on the screen is read 20 messages at a time and refreshes after an answer; a question
 * reads 100.
 */
import { effectScope } from 'vue'
import { describe, expect, it, onTestFinished } from 'vitest'
import { asFailure, NOT_SERVED, type ConnectionPreferredRow } from '@numen/plugin-sdk'
import { acp, type chathistory } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { createAgentConnections, failWith, say, stopFor, type TaskScript } from '../fixtures'
import { useConversation } from '../thread'
import { useAgentHistory } from './useAgentHistory'

const flushPromises = () => new Promise((resolve) => setTimeout(resolve, 0))

const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'

type Answer = (prompt: string) => TaskScript

const answerInWords: Answer = (prompt) => ({ frames: [say(`Answer to ${prompt}`)] })

function openTab(api: chathistory.ChatHistoryApi, answer: Answer = answerInWords) {
  const agent = createAgentConnections((request) => answer(request.prompt))
  const scope = effectScope()
  onTestFinished(() => scope.stop())
  let preferred: ConnectionPreferredRow | undefined
  const tab = scope.run(() => {
    const conversation = useConversation({
      connections: agent.host,
      conversation: chatId,
      getPreferredRow: () => preferred,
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
    calls: agent.calls,
    ask: async (question: string) => {
      await tab.conversation.ask(question)
      await flushPromises()
    },
    reopen: () =>
      tab.history.session.restore({ chatId, isArchived: true, question: '', model: null }),
    choose: (connectionId: string) => {
      preferred = { connectionId, options: {}, isExclusive: true }
    },
    listSent: () =>
      agent.calls.at(-1)!.request.history.map(({ role, text }) => {
        return `${role === acp.HistoryRole.PERSON ? 'person' : 'agent'}: ${text}`
      }),
  }
}

const isContextRead = ({ limit }: chathistory.MessageQuery) => limit === 100

function createDisabledArchive(): chathistory.ChatHistoryApi {
  const refuse = async () => asFailure({ code: NOT_SERVED, message: 'HTTP 404' })
  return {
    ...chathistorytest.createMemoryArchive(),
    listChats: refuse,
    getMessages: refuse,
    turns: { beginTurn: refuse, finishTurn: refuse },
  }
}

describe('the earlier messages of a question', () => {
  it('are none for the first question and the whole conversation for the next ones', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const tab = openTab(archive)

    await tab.ask('one')
    expect(tab.listSent()).toEqual([])
    const first = tab.calls[0]?.request.savedTurn
    expect(first).toMatchObject({ parentId: '', answerId: expect.any(String) })
    await tab.ask('two')
    expect(tab.calls[1]?.request.savedTurn).toMatchObject({ parentId: first?.answerId })
    await tab.ask('three')

    expect(tab.listSent()).toEqual([
      'person: one',
      'agent: Answer to one',
      'person: two',
      'agent: Answer to two',
    ])
    expect(archive.reads.filter(isContextRead)).toEqual([])
  })

  it('come from the archive once in a chat that was opened again', async () => {
    const archive = chathistorytest.createMemoryArchive()
    await openTab(archive).ask('one')
    const tab = openTab(archive)
    await tab.reopen()

    await tab.ask('two')
    expect(tab.listSent()).toEqual(['person: one', 'agent: Answer to one'])
    await tab.ask('three')

    expect(tab.listSent()).toHaveLength(4)
    expect(archive.reads.filter(isContextRead)).toHaveLength(1)
  })

  it('go to the agent the person switches to and back to the first one', async () => {
    const tab = openTab(chathistorytest.createMemoryArchive())
    tab.choose('numen')
    await tab.ask('one')
    tab.choose('claude')
    await tab.ask('two')
    tab.choose('numen')
    await tab.ask('three')

    expect(tab.calls.map((call) => call.options?.preferred?.connectionId)).toEqual([
      'numen',
      'claude',
      'numen',
    ])
    expect(tab.listSent()).toEqual([
      'person: one',
      'agent: Answer to one',
      'person: two',
      'agent: Answer to two',
    ])
  })

  it('are the newest of the chat while an older page is on the screen', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const first = openTab(archive)
    for (let index = 0; index < 45; index++) await first.ask(`q${index}`)
    const tab = openTab(archive)
    await tab.reopen()
    for (let page = 0; page < 3; page++) await tab.history.pagination.loadEarlier()
    expect(tab.history.pagination.canLoadLater.value).toBe(true)

    await tab.ask('latest')

    expect(tab.listSent().slice(-2)).toEqual(['person: q44', 'agent: Answer to q44'])
  })

  const unfinished: readonly [string, TaskScript][] = [
    ['stopped', { frames: [say('Half')], end: failWith('canceled') }],
    ['failed', { frames: [say('Half')], end: failWith('allFailed') }],
    ['was refused', { frames: [say('Half')], end: stopFor(acp.StopReason.REFUSAL) }],
  ]

  describe.each([
    ['with Chat History', chathistorytest.createMemoryArchive],
    ['without Chat History', createDisabledArchive],
  ])('%s', (_, createArchive) => {
    it.each(unfinished)('hold no answer that %s', async (_, script) => {
      const tab = openTab(createArchive(), (prompt) =>
        prompt === 'one' ? script : answerInWords(prompt),
      )

      await tab.ask('one')
      await tab.ask('two')

      expect(tab.listSent()).toEqual(['person: one'])
    })
  })

  it('come from the open tab while Chat History is disabled', async () => {
    const tab = openTab(createDisabledArchive())

    await tab.ask('one')
    await tab.ask('two')

    expect(tab.listSent()).toEqual(['person: one', 'agent: Answer to one'])
    expect(tab.calls[1]?.request.savedTurn).toBeUndefined()
  })

  it('hold nothing of a deleted chat', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const tab = openTab(archive)
    await tab.ask('one')
    await archive.deleteChat(chatId)

    await expect(tab.conversation.ask('two')).rejects.toThrow()

    expect(tab.calls).toHaveLength(1)
  })
})
