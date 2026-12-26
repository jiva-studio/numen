import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { createClient, type CallOptions } from './index'

const start = {
  chatId: 'chat',
  runId: 'run',
  questionId: 'question',
  answerId: 'answer',
  parentId: '',
  text: 'Wolves',
  agent: '',
  model: '',
}
const receipt = { isStarted: true, revision: 1, chatId: 'chat', runId: 'run', answerId: 'answer' }

function createHistory(isSaved = true) {
  const sent: { method: string; request: object; options: CallOptions | undefined }[] = []
  const history = createClient(() => 'orchard', {
    call: async (method, request, options) => {
      sent.push({ method, request, options })
      if (method === 'BeginTurn') return asValue(receipt)
      return isSaved ? asValue({}) : asFailure({ code: 'unavailable', message: 'Disconnected' })
    },
    async *stream() {
      return null
    },
  })
  return { history, sent }
}

describe('a window that goes away while the agent answers', () => {
  let page: EventTarget

  beforeEach(() => {
    page = new EventTarget()
    vi.stubGlobal('window', page)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('marks its unfinished run interrupted with a request that outlives it', async () => {
    const { history, sent } = createHistory()
    await history.turns.beginTurn(start)

    page.dispatchEvent(new Event('pagehide'))
    page.dispatchEvent(new Event('pagehide'))

    expect(sent.slice(1)).toStrictEqual([
      {
        method: 'FinishTurn',
        request: {
          vaultId: 'orchard',
          chatId: 'chat',
          runId: 'run',
          sequence: 1,
          status: 'interrupted',
          text: '',
          error: '',
        },
        options: { isKeptAlive: true },
      },
    ])
  })

  it('sends nothing for a run whose answer was saved', async () => {
    const { history, sent } = createHistory()
    await history.turns.beginTurn(start)
    await history.turns.finishTurn({
      chatId: 'chat',
      runId: 'run',
      sequence: 1,
      text: 'Pack',
      status: 'completed',
    })

    page.dispatchEvent(new Event('pagehide'))

    expect(sent.map((one) => one.method)).toStrictEqual(['BeginTurn', 'FinishTurn'])
  })

  it('still ends a run whose answer did not reach the archive', async () => {
    const { history, sent } = createHistory(false)
    await history.turns.beginTurn(start)
    await history.turns.finishTurn({
      chatId: 'chat',
      runId: 'run',
      sequence: 1,
      text: 'Pack',
      status: 'completed',
    })

    page.dispatchEvent(new Event('pagehide'))

    expect(sent.at(-1)?.options).toStrictEqual({ isKeptAlive: true })
  })
})
