import { flushPromises } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { browserClock } from '@numen/ui'
import { acp } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import type { ChatHistoryApi } from '../index'
import type { Ask } from '../lib/chat'
import { useChats } from './useChats'

const answerInWords: Ask = ({ text }) => Promise.resolve(asValue({ text: `Answer to ${text}` }))

function openChats(history?: ChatHistoryApi, answer: Ask = answerInWords) {
  const sent: (readonly string[])[] = []
  const ask: Ask = (question, show) => {
    sent.push(
      (question.earlier ?? []).map(({ role, text }) => {
        return `${role === acp.HistoryRole.PERSON ? 'person' : 'agent'}: ${text}`
      }),
    )
    return answer(question, show)
  }
  const talk = useChats({
    ...(history ? { history } : {}),
    initial: [],
    ask,
    undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
    readRunReplies: () => Promise.resolve(new Map()),
    onRejected: () => undefined,
    now: 'Now',
    vaultId: 'garden',
    clock: browserClock,
    getModel: () =>
      Promise.resolve(asValue({ connectionId: 'numen', value: 'local', title: 'Local' })),
  })
  const say = async (text: string): Promise<void> => {
    talk.send(text, talk.chats.value[0]?.id ?? null)
    await flushPromises()
  }
  return { talk, sent, say }
}

describe.each([
  ['with Chat History', () => chathistorytest.createMemoryArchive()],
  ['without Chat History', () => undefined],
])('the earlier messages of a question %s', (_, createHistory) => {
  it('are the conversation before it', async () => {
    const { sent, say } = openChats(createHistory())

    await say('one')
    await say('two')
    await say('three')

    expect(sent).toEqual([
      [],
      ['person: one', 'agent: Answer to one'],
      ['person: one', 'agent: Answer to one', 'person: two', 'agent: Answer to two'],
    ])
  })

  it.each<[string, Awaited<ReturnType<Ask>>]>([
    ['stopped', asValue({ text: 'Half', isStopped: true })],
    ['failed', asFailure('Disconnected')],
    ['ended with a failure', asValue({ text: 'Half', failure: 'Disconnected' })],
  ])('hold no answer that %s', async (_, reply) => {
    const { sent, say } = openChats(createHistory(), (question, show) => {
      if (question.text !== 'one') return answerInWords(question, show)
      show({ step: '', text: 'Half', isRunning: true })
      return Promise.resolve(reply)
    })

    await say('one')
    await say('two')

    expect(sent).toEqual([[], ['person: one']])
  })
})

describe('the earlier messages of a chat that was opened again', () => {
  it('come from the archive once, also while an older page is on the screen', async () => {
    const archive = chathistorytest.createMemoryArchive()
    const first = openChats(archive)
    for (let index = 0; index < 45; index++) await first.say(`q${index}`)
    const chatId = [...archive.chats.keys()][0]!
    const { talk, sent, say } = openChats(archive)
    await talk.archive!.open({ chatId })
    for (let page = 0; page < 3; page++) await talk.archive!.loadEarlier()
    expect(talk.archive!.opened.value?.hasLater).toBe(true)
    const isWholeRead = ({ limit = 0 }: { readonly limit?: number }) => limit === 100

    await say('latest')
    await say('again')

    expect(sent[0]?.slice(-2)).toEqual(['person: q44', 'agent: Answer to q44'])
    expect(sent[1]?.slice(-2)).toEqual(['person: latest', 'agent: Answer to latest'])
    expect(archive.reads.filter(isWholeRead)).toHaveLength(1)
  })
})
