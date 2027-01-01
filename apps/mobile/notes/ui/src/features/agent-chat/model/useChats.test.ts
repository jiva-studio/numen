import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue, type Result } from '@numen/result'
import { browserClock } from '@numen/ui'
import { acp } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import type { AgentModel, Ask, LiveTurn, ReadRunReplies, Undo } from '../lib/chat'
import { getReplyActions } from '../lib/chat'
import { createAgentModel } from './createAgentModel'
import { useChats } from './useChats'

type Question = Parameters<Ask>[0]

const HERON: AgentModel = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }

const withHeron = () => Promise.resolve(asValue(HERON))

function startChats(
  ask: Ask,
  getModel: () => Promise<Result<AgentModel, string>> = withHeron,
  undo: Undo = () => Promise.resolve(asValue({ undone: ['Seeds.md'], kept: [] })),
  readRunReplies: ReadRunReplies = () => Promise.resolve(new Map()),
) {
  const history = chathistorytest.createMemoryArchive()
  const rejected: (string | undefined)[][] = []
  const talk = useChats({
    history,
    ask,
    undo,
    readRunReplies,
    onRejected: (text, reason) => {
      rejected.push([text, reason])
    },
    now: 'Now',
    vaultId: 'garden',
    getModel,
    clock: browserClock,
    storage: createMemoryStorage(),
  })
  return { ...talk, history, rejected }
}

async function openMarch(ask: Ask) {
  const talk = startChats(ask)
  const ids = { chatId: 'march', runId: 'run-march' }
  await talk.history.turns.beginTurn({
    ...ids,
    questionId: 'question',
    answerId: 'answer',
    parentId: '',
    text: 'What to plant?',
    agent: 'numen-agent',
    model: 'example/heron',
  })
  await talk.history.turns.finishTurn({
    ...ids,
    sequence: 1,
    text: 'Kale',
    status: 'completed',
  })
  await talk.archive.open({ chatId: 'march' })
  return talk
}

const PEAS = { text: 'Added peas', changes: [{ path: 'Seeds.md' }], run: 'run-peas' }

const askAboutPeas: Ask = (question) =>
  Promise.resolve(asValue(question.text === 'Add peas' ? PEAS : { text: question.text }))

function createAgent(reply: Awaited<ReturnType<Ask>>, steps: readonly LiveTurn[] = []) {
  const questions: Question[] = []
  let finish: () => void = () => undefined
  const isHeld = { value: false }
  const ask: Ask = async (question, show) => {
    questions.push(question)
    for (const step of steps) show(step)
    if (isHeld.value) await new Promise<void>((resolve) => (finish = resolve))
    return reply
  }
  return { ask, questions, hold: () => (isHeld.value = true), finish: () => finish() }
}

describe('useChats', () => {
  it('starts a chat for a message sent from the views and shows the reply in the card', async () => {
    const agent = createAgent(asValue({ text: '', changes: [{ path: 'Lists/Seeds.md' }] }))
    const talk = startChats(agent.ask)
    talk.send('Add peas to the list', null)
    await flushPromises()
    expect(talk.chats.value[0]).toMatchObject({ title: 'Add peas to the list' })
    expect(talk.chats.value[0]?.turns.at(-1)).toMatchObject({
      changes: [{ path: 'Lists/Seeds.md' }],
      isMine: false,
    })
    expect(talk.card.value).toMatchObject({ text: 'Changed: Seeds', isRunning: false })
  })

  it('shows the step and the text in the card while the agent works', async () => {
    const agent = createAgent(asValue({ text: 'Peas go out in March' }), [
      { step: 'search Beds', text: '', isRunning: true },
      { step: '', text: 'Peas go', isRunning: true },
    ])
    agent.hold()
    const talk = startChats(agent.ask)
    talk.send('When do peas go out?', null)
    await flushPromises()
    expect(talk.card.value).toMatchObject({ step: '', text: 'Peas go', isRunning: true })
    agent.finish()
    await flushPromises()
    expect(talk.card.value).toMatchObject({ text: 'Peas go out in March', isRunning: false })
  })

  it('measures first text separately from preparing the request and finishing it', async () => {
    const names = [
      'model-resolution',
      'request-ready',
      'first-text',
      'response-first-text',
      'total',
    ]
    const read = () =>
      names.map((name) => performance.getEntriesByName(`numen.agent.${name}`).length)
    for (const name of names) performance.clearMeasures(`numen.agent.${name}`)
    const agent = createAgent(asValue({ text: 'Peas' }), [
      { step: 'Reading', text: '', isRunning: true },
      { step: '', text: 'Peas', isRunning: true },
    ])
    agent.hold()
    const talk = startChats(agent.ask)
    talk.send('When do peas go out?', null)
    await flushPromises()
    expect(read()).toEqual([1, 1, 1, 1, 0])

    agent.finish()
    await flushPromises()
    expect(read()).toEqual([1, 1, 1, 1, 1])
  })

  it('keeps the agent working after the card is put away, and its reply goes to the chat', async () => {
    const agent = createAgent(asValue({ text: 'Peas go out in March' }), [
      { step: 'search Beds', text: '', isRunning: true },
    ])
    agent.hold()
    const talk = startChats(agent.ask)
    talk.send('When do peas go out?', null)
    await flushPromises()
    talk.dismiss()
    expect(talk.answers.live.value?.turn).toMatchObject({ step: 'search Beds', isRunning: true })
    agent.finish()
    await flushPromises()
    expect(talk.card.value).toBeNull()
    expect(talk.answers.live.value).toBeNull()
    expect(talk.chats.value[0]?.turns.at(-1)).toMatchObject({ text: 'Peas go out in March' })
  })

  it('adds a message sent in a chat to it, with no card above the bar', async () => {
    const agent = createAgent(asValue({ text: 'Peas' }))
    const talk = await openMarch(agent.ask)
    talk.send('And in April?', 'march')
    await flushPromises()
    expect(talk.chats.value).toHaveLength(1)
    expect(talk.chats.value[0]?.turns.map((turn) => turn.text)).toEqual([
      'What to plant?',
      'Kale',
      'And in April?',
      'Peas',
    ])
    expect(agent.questions[0]?.earlier).toStrictEqual([
      { role: acp.HistoryRole.PERSON, text: 'What to plant?' },
      { role: acp.HistoryRole.AGENT, text: 'Kale' },
    ])
    expect(agent.questions[0]?.savedTurn).toEqual({
      parentId: talk.chats.value[0]?.turns[1]?.messageId,
      answerId: talk.chats.value[0]?.turns[3]?.messageId,
    })
    expect(talk.card.value).toBeNull()
  })

  it('keeps the progress of the latest message when an earlier one ends after it started', async () => {
    const ends: (() => void)[] = []
    const ask: Ask = async (question, show) => {
      await new Promise<void>((resolve) => ends.push(resolve))
      show({ step: 'late', text: '', isRunning: true })
      return asValue({ text: question.text })
    }
    const talk = startChats(ask)
    talk.send('First', null)
    await flushPromises()
    talk.startChat()
    talk.send('Second', null)
    await flushPromises()
    ends[0]?.()
    await flushPromises()
    expect(talk.answers.live.value?.turn).toStrictEqual({ step: '', text: '', isRunning: true })
  })

  it('gives the chats of two phones different ids', async () => {
    const agent = createAgent(asValue({ text: 'Peas' }))
    startChats(agent.ask).send('Add peas', null)
    startChats(agent.ask).send('Add beans', null)
    await flushPromises()
    const [first, second] = agent.questions
    expect(first?.chatId).not.toBe(second?.chatId)
  })

  it('says in the card and in the chat why the agent gave no reply', async () => {
    const talk = startChats(createAgent(asFailure('No connection answers the agent')).ask)
    talk.send('Add peas', null)
    await flushPromises()
    expect(talk.chats.value[0]?.turns).toMatchObject([
      { isMine: true, text: 'Add peas' },
      {
        isMine: false,
        text: 'No connection answers the agent',
        failure: 'No connection answers the agent',
      },
    ])
    expect(talk.card.value).toMatchObject({
      text: 'No connection answers the agent',
      isRunning: false,
    })
  })

  it('gives the message back with why the models could not be listed, without asking', async () => {
    const reason = 'the provider of the connection is unavailable: unavailable'
    const agent = createAgent(asValue({ text: 'Peas' }))
    const models = createAgentModel(() => Promise.resolve(asFailure(reason)))
    const talk = startChats(agent.ask, models.getModel)
    talk.send('Add peas', null)
    await flushPromises()
    expect(agent.questions).toStrictEqual([])
    expect(talk.rejected).toStrictEqual([['Add peas', reason]])
    expect(talk.chats.value).toStrictEqual([])
    expect(talk.card.value).toBeNull()
  })
})

describe('the undo of a reply', () => {
  const getReply = (talk: ReturnType<typeof useChats>, at = 1) => talk.chats.value[0]?.turns[at]

  async function sendPeas(undo?: Undo) {
    const talk = startChats(askAboutPeas, withHeron, undo)
    talk.send('Add peas', null)
    await flushPromises()
    return talk
  }

  it('offers to undo a reply that changed notes, in the card and in the chat', async () => {
    const talk = await sendPeas()
    expect(talk.card.value?.actions).toEqual(['undo'])
    expect(getReplyActions(getReply(talk)!)).toEqual(['undo'])
  })

  it('offers nothing on a reply that changed no note', async () => {
    const talk = startChats(askAboutPeas)
    talk.send('When do peas go out?', null)
    await flushPromises()
    expect(talk.card.value?.actions).toEqual([])
    expect(getReplyActions(getReply(talk)!)).toEqual([])
  })

  it('shows only the next answer in the card, without the actions of the one before it', async () => {
    let finish: () => void = () => undefined
    const talk = startChats(async (question, show) => {
      if (question.text === 'Thanks') await new Promise<void>((resolve) => (finish = resolve))
      return askAboutPeas(question, show)
    })
    talk.send('Add peas', null)
    await flushPromises()
    expect(talk.card.value?.actions).toEqual(['undo'])
    talk.send('Thanks', null)
    await flushPromises()
    expect(talk.card.value).toMatchObject({ text: '', isRunning: true, actions: [] })
    finish()
    await flushPromises()
    expect(talk.card.value).toMatchObject({ text: 'Thanks', isRunning: false, actions: [] })
  })

  it('undoes an earlier reply of the chat after new messages', async () => {
    const runs: string[] = []
    const talk = await sendPeas((_vaultId, run) => {
      runs.push(run)
      return Promise.resolve(asValue({ undone: ['Seeds.md'], kept: ['Beds.md'] }))
    })
    talk.send('Thanks', talk.chats.value[0]!.id)
    await flushPromises()
    talk.undo('run-peas')
    await flushPromises()
    expect(runs).toEqual(['run-peas'])
    expect(getReply(talk)).toMatchObject({
      text: 'Added peas',
      undo: { note: 'Undone: Seeds. Changed since, kept: Beds' },
    })
    expect(getReplyActions(getReply(talk)!)).toEqual([])
    expect(talk.card.value).toBeNull()
  })

  it('offers the undo again when the history read again holds the run as not undone', async () => {
    let run = ''
    const ask: Ask = (question) => {
      run = question.runId!
      return Promise.resolve(asValue({ ...PEAS, run }))
    }
    const talk = startChats(ask, withHeron, undefined, (_vaultId, runs) =>
      Promise.resolve(
        new Map(runs.map((one) => [one, { changes: PEAS.changes, run: one }] as const)),
      ),
    )
    talk.send('Add peas', null)
    await flushPromises()
    talk.undo(run)
    await flushPromises()
    const chatId = talk.chats.value[0]!.id
    const elsewhere = { chatId, runId: 'run-elsewhere' }
    await talk.history.turns.beginTurn({
      ...elsewhere,
      questionId: 'elsewhere-question',
      answerId: 'elsewhere-answer',
      parentId: talk.chats.value[0]!.turns.at(-1)!.messageId!,
      text: 'And beans?',
      agent: 'numen-agent',
      model: 'example/heron',
    })
    await talk.history.turns.finishTurn({
      ...elsewhere,
      sequence: 1,
      text: 'Beans too',
      status: 'completed',
    })

    await talk.archive.open({ chatId })
    await flushPromises()

    const reply = talk.chats.value[0]!.turns.find((turn) => turn.run === run)
    expect(reply).toBeDefined()
    expect(reply?.undo).toBeUndefined()
  })

  it('shows one undo in the card and in the chat', async () => {
    const talk = await sendPeas()
    talk.undo('run-peas')
    await flushPromises()
    expect(talk.card.value).toMatchObject({
      text: 'Added peas',
      note: 'Undone: Seeds',
      actions: [],
    })
    expect(getReply(talk)?.undo?.note).toBe('Undone: Seeds')
  })

  it('asks the core once while an undo is running', async () => {
    const runs: string[] = []
    const talk = await sendPeas((_vaultId, run) => {
      runs.push(run)
      return new Promise(() => undefined)
    })
    talk.undo('run-peas')
    talk.undo('run-peas')
    expect(runs).toEqual(['run-peas'])
    expect(talk.card.value?.actions).toEqual([])
  })

  it('says why an undo failed and offers it again', async () => {
    const answers = [
      asFailure('The vault is not open'),
      asValue({ undone: ['Seeds.md'], kept: [] }),
    ]
    const talk = await sendPeas(() => Promise.resolve(answers.shift()!))
    talk.undo('run-peas')
    await flushPromises()
    expect(talk.card.value).toMatchObject({ note: 'The vault is not open', actions: ['undo'] })
    expect(getReplyActions(getReply(talk)!)).toEqual(['undo'])
    talk.undo('run-peas')
    await flushPromises()
    expect(talk.card.value).toMatchObject({ note: 'Undone: Seeds', actions: [] })
  })
})
