/**
 * What the panel makes of the frames of an agent task.
 *
 * Each of these has a failure that looks like nothing at all: a question with
 * no answer under it, a line about work that never comes down, or a reason
 * from one exchange landing in the next.
 */
import { describe, expect, it } from 'vitest'
import type { ConnectionHost } from '@numen/plugin-sdk'
import { acp } from '@numen/plugin-sdk/contracts'
import type { Paint } from '@numen/ui'
import { useConversation as baseUseConversation } from './conversation'
import {
  callTool,
  createAgentConnections,
  endTool,
  failWith,
  say,
  showPlan,
  stopFor,
  think,
  writeTool,
  type FrameInit,
} from '../../fixtures'

const now: Paint = (draw) => draw()

/** What one conversation is called. Every question it sends carries it. */
const called = 'conversation:one'

const flushPromises = () => new Promise((resolve) => setTimeout(resolve, 0))

const useConversation = (connections: ConnectionHost, paint: Paint = now) =>
  baseUseConversation({ connections, conversation: called, paint })

const open = (script: Parameters<typeof createAgentConnections>[0], paint?: Paint) => {
  const agent = createAgentConnections(script)
  return { conversation: useConversation(agent.host, paint), calls: agent.calls }
}

const createHold = () => {
  let release: () => void = () => undefined
  const hold = new Promise<void>((go) => {
    release = go
  })
  return { hold, release }
}

const askHeld = async (frames: readonly FrameInit[]) => {
  const { hold, release } = createHold()
  const { conversation } = open({ frames, hold })
  const asked = conversation.ask('q')
  await flushPromises()
  const finish = async () => {
    release()
    await asked
  }
  return { conversation, finish }
}

type Drawn = ReturnType<typeof useConversation>
const getDrawnTurns = (conversation: Drawn) =>
  conversation.turns.value.map((turn) => [turn.voice, turn.text, turn.state])

describe('the request', () => {
  it('runs one agent task with the question as typed, under the conversation id', async () => {
    const { conversation, calls } = open({ frames: [say('Two notes.')] })

    await conversation.ask('what is here?')

    expect(calls).toHaveLength(1)
    expect(calls[0]?.operation).toBe('acp.task')
    expect(calls[0]?.request.prompt).toBe('what is here?')
    expect(calls[0]?.request.conversation).toBe(called)
    expect(calls[0]?.request.vaultId).toBe('')
    expect(calls[0]?.options?.priority).toBe('interactive')
  })

  it('carries the tool context and the vault it was made with', async () => {
    const agent = createAgentConnections({ frames: [say('Done.')] })
    const conversation = baseUseConversation({
      connections: agent.host,
      conversation: called,
      toolContext: { 'md.numen.views.flashcards.studio/deck': 'decks/Orchard.md' },
      vault: 'vault-orchard',
      paint: now,
    })

    await conversation.ask('why?')

    expect(agent.calls[0]?.request.toolContext).toStrictEqual({
      'md.numen.views.flashcards.studio/deck': 'decks/Orchard.md',
      'app/run': expect.any(String),
    })
    expect(agent.calls[0]?.request.vaultId).toBe('vault-orchard')
  })

  it('is not made for an empty question', async () => {
    const { conversation, calls } = open({ frames: [say('Two notes.')] })

    await conversation.ask('')

    expect(calls).toHaveLength(0)
    expect(conversation.turns.value).toStrictEqual([])
  })

  it('is not made while an answer is on its way', async () => {
    const { hold, release } = createHold()
    const { conversation, calls } = open({ frames: [], hold })
    const first = conversation.ask('one')
    await flushPromises()

    await conversation.ask('two')
    release()
    await first

    expect(calls.map((one) => one.request.prompt)).toStrictEqual(['one'])
  })
})

describe('an answer', () => {
  it('grows as its pieces arrive and settles when the task ends', async () => {
    const { conversation } = open({ frames: [say('Two '), say('notes.')] })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'Two notes.', undefined],
    ])
  })

  it('says the agent returned nothing when the turn ended with no words', async () => {
    const { conversation } = open({ frames: [callTool('c1', 'Search notes'), endTool('c1')] })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['doing', 'Search notes', 'settled'],
      ['response', 'The agent returned no answer.', undefined],
    ])
  })

  it('ends quietly when the agent cancelled the turn', async () => {
    const { conversation } = open({ frames: [], end: stopFor(acp.StopReason.CANCELED) })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([['prompt', 'what is here?', undefined]])
  })

  it.each([
    [acp.StopReason.MAX_TOKENS, 'The answer reached the length limit of the model.'],
    [acp.StopReason.MAX_TURN_REQUESTS, 'The agent reached its limit of requests for one question.'],
    [acp.StopReason.REFUSAL, 'The agent refused to answer.'],
  ])('keeps what arrived and says why the turn stopped short (%s)', async (reason, sentence) => {
    const { conversation } = open({ frames: [say('Half of it')], end: stopFor(reason) })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'Half of it', undefined],
      ['response', sentence, 'failed'],
    ])
  })
})

describe('a task that fails', () => {
  it('names each connection that failed and why in a failed turn', async () => {
    const { conversation } = open({
      frames: [],
      end: failWith(
        'allFailed',
        { connectionName: 'Orchard agent', code: 'rejectedKey' },
        { connectionName: 'Meadow agent', code: 'unavailable' },
      ),
    })

    await conversation.ask('what is here?')

    expect(conversation.turns.value.at(-1)).toMatchObject({
      voice: 'response',
      text: 'Orchard agent: key rejected; Meadow agent: unavailable',
      state: 'failed',
    })
  })

  it('marks the answer failed without saying it again when the answer already ends with it', async () => {
    const { conversation } = open({
      frames: [say('Orchard agent: payment required')],
      end: failWith('allFailed', { connectionName: 'Orchard agent', code: 'paymentRequired' }),
    })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'Orchard agent: payment required', 'failed'],
    ])
  })

  it.each([
    [
      'marks the answer failed when it ends with the error, whatever the whitespace',
      'Prefix. Orchard agent: rate limited  ',
      [{ connectionName: 'Orchard agent', code: 'rateLimited' }],
      [['response', 'Prefix. Orchard agent: rate limited  ', 'failed']],
    ],
    [
      'shows an error the answer does not end with below the answer',
      'Hello',
      [{ connectionName: 'Orchard agent', code: 'invalidRequest' }],
      [
        ['response', 'Hello', undefined],
        ['response', 'Orchard agent: invalid request', 'failed'],
      ],
    ],
    [
      'says the agent is unreachable below the answer when the error names no connection',
      'Hello',
      [],
      [
        ['response', 'Hello', undefined],
        ['response', 'Agent unreachable.', 'failed'],
      ],
    ],
    [
      'says the agent is unreachable when the error names no connection and there is no answer',
      '',
      [],
      [['response', 'Agent unreachable.', 'failed']],
    ],
  ] as const)('%s', async (_, answer, rows, turns) => {
    const { conversation } = open({ frames: [say(answer)], end: failWith('allFailed', ...rows) })

    await conversation.ask('q')

    expect(getDrawnTurns(conversation).slice(1)).toEqual(turns)
  })

  it.each([
    ['canceled', []],
    ['noConnection', [['response', 'No agent is set up.', 'failed']]],
  ] as const)('keeps the answer so far when it ends as %s', async (error, turns) => {
    const { conversation } = open({ frames: [say('Partial')], end: failWith(error) })

    await conversation.ask('q')

    expect(getDrawnTurns(conversation).slice(1)).toEqual([
      ['response', 'Partial', undefined],
      ...turns,
    ])
  })

  it('says no agent is set up, and offers the settings, when the plugin has no row', async () => {
    const { conversation } = open({ frames: [], end: failWith('noConnection') })

    await conversation.ask('what is here?')

    expect(conversation.turns.value.at(-1)).toMatchObject({
      voice: 'response',
      text: 'No agent is set up.',
      state: 'failed',
      offersSettings: true,
    })
  })

  it('says the agent could not be reached when the task breaks off, and leaves no wait', async () => {
    const broken: ConnectionHost = {
      call: async function* () {
        throw new Error('the window lost the core')
      },
    }
    const conversation = useConversation(broken)

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'Agent unreachable.', 'failed'],
    ])
    expect(conversation.isAnswerPending.value).toBe(false)
  })

  it('settles the plan and the answer so far when the task breaks off', async () => {
    const { conversation } = open({
      frames: [
        showPlan({ content: 'Step 1', status: acp.PlanEntryStatus.IN_PROGRESS }),
        say('Partial'),
        say('Never'),
      ],
      delay: async (index) => {
        if (index === 2) throw new Error('transport broke')
      },
    })

    await conversation.ask('q')

    expect(getDrawnTurns(conversation).slice(1)).toEqual([
      ['plan', '', 'settled'],
      ['response', 'Partial', undefined],
      ['response', 'Agent unreachable.', 'failed'],
    ])
  })
})

describe('the wait', () => {
  it('is up before any frame has arrived', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [], hold })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['doing', 'Thinking', 'arriving'],
    ])

    release()
    await asked
  })

  it('hides on the first frame', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [say('Two')], hold })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(conversation.turns.value.map((turn) => turn.text)).not.toContain('Thinking')

    release()
    await asked
  })

  it('goes back up once the tools in hand have ended', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [callTool('c1', 'Read note'), endTool('c1')],
      hold,
    })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(getDrawnTurns(conversation).slice(1)).toEqual([
      ['doing', 'Read note', 'settled'],
      ['doing', 'Thinking', 'arriving'],
    ])

    release()
    await asked
  })

  it('goes back up after a tool that had ended when it was shown', async () => {
    const { conversation, finish } = await askHeld([
      showPlan({ content: 'Step 1', status: acp.PlanEntryStatus.PENDING }),
      {
        update: {
          case: 'toolCall',
          value: {
            toolCallId: 'c1',
            title: 'Read note',
            status: acp.ToolCallStatus.COMPLETED,
            content: [],
            locations: [],
          },
        },
      },
    ])

    expect(getDrawnTurns(conversation).slice(2)).toEqual([
      ['doing', 'Read note', 'settled'],
      ['doing', 'Thinking', 'arriving'],
    ])
    await finish()
  })

  it('hides under a plan', async () => {
    const { conversation, finish } = await askHeld([
      showPlan({ content: 'Step 1', status: acp.PlanEntryStatus.PENDING }),
    ])

    expect(conversation.turns.value.map((turn) => turn.voice)).toEqual(['prompt', 'plan'])
    await finish()
  })

  it('leaves nothing saying the agent is working once the task ends', async () => {
    const { conversation } = open({ frames: [callTool('c1', 'Read note')] })

    await conversation.ask('what is here?')

    expect(conversation.turns.value.filter((turn) => turn.state === 'arriving')).toEqual([])
  })
})

describe('the line about work', () => {
  it('says the title of the tool and what the call is about', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [callTool('c1', 'Read note', { subject: 'Pear trees' })],
      hold,
    })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(conversation.turns.value.at(-1)).toMatchObject({
      voice: 'doing',
      text: 'Read note',
      subject: 'Pear trees',
      state: 'arriving',
    })

    release()
    await asked
  })

  it('settles when its call has ended, completed or failed', async () => {
    for (const status of [acp.ToolCallStatus.COMPLETED, acp.ToolCallStatus.FAILED]) {
      const { hold, release } = createHold()
      const { conversation } = open({
        frames: [callTool('c1', 'Read note'), endTool('c1', status)],
        hold,
      })
      const asked = conversation.ask('what is here?')
      await flushPromises()

      expect(conversation.turns.value.find((turn) => turn.text === 'Read note')?.state).toBe(
        'settled',
      )

      release()
      await asked
    }
  })

  it('is a line for each tool, settled when its call ends', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [callTool('c1', 'Read note'), callTool('c2', 'Search notes'), endTool('c1')],
      hold,
    })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(getDrawnTurns(conversation).slice(1)).toEqual([
      ['doing', 'Read note', 'settled'],
      ['doing', 'Search notes', 'arriving'],
    ])

    release()
    await asked
  })

  it.each([
    ['words', say('Answer')],
    ['reasoning', think('hmm')],
  ])('settles when %s arrive before its call ended', async (_, frame) => {
    const { conversation, finish } = await askHeld([callTool('c1', 'Read note'), frame])

    expect(conversation.turns.value.find((turn) => turn.text === 'Read note')?.state).toBe(
      'settled',
    )
    await finish()
  })

  it('stays as it is through words and writes with nothing in them', async () => {
    const { conversation, finish } = await askHeld([
      callTool('c1', 'Read note'),
      say(''),
      writeTool('c1', 'a.md', ''),
    ])

    const line = conversation.turns.value.at(-1)
    expect(line).toMatchObject({ text: 'Read note', subject: '', state: 'arriving' })
    expect(line).not.toHaveProperty('aside')
    await finish()
  })

  it('stays above the answer that follows it', async () => {
    const { conversation } = open({
      frames: [callTool('c1', 'Read note'), endTool('c1'), say('Two notes.')],
    })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['doing', 'Read note', 'settled'],
      ['response', 'Two notes.', undefined],
    ])
  })

  it('shows below an answer already started, and stays when the task ends', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [say('First I look.'), callTool('c1', 'Read note'), endTool('c1')],
      hold,
    })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'First I look.', undefined],
      ['doing', 'Read note', 'settled'],
      ['doing', 'Thinking', 'arriving'],
    ])

    release()
    await asked
    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'First I look.', undefined],
      ['doing', 'Read note', 'settled'],
    ])
  })
})

describe('the reasoning of the model', () => {
  it('closes the answer so far, keeps the lines about work and puts the wait up', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [
        say('First I look.'),
        callTool('c1', 'Read note'),
        endTool('c1'),
        think('The note has two beds.'),
      ],
      hold,
    })
    const asked = conversation.ask('what is here?')
    await flushPromises()

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'First I look.', undefined],
      ['doing', 'Read note', 'settled'],
      ['doing', 'Thinking', 'arriving'],
    ])

    release()
    await asked
  })

  it('starts a new answer for the words that follow it', async () => {
    const { conversation } = open({
      frames: [say('First I look.'), think('Two beds.'), say('There are two beds.')],
    })

    await conversation.ask('what is here?')

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'what is here?', undefined],
      ['response', 'First I look.', undefined],
      ['response', 'There are two beds.', undefined],
    ])
  })
})

describe('a call that writes a note', () => {
  it('says how many characters of the note have arrived while it is written', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [
        callTool('c1', 'Write note', { subject: 'Pear trees', path: 'notes/Pear trees.md' }),
        writeTool('c1', 'notes/Pear trees.md', '# Pear trees\n\nPlanted in rows of twelve.'),
        writeTool(
          'c1',
          'notes/Pear trees.md',
          '# Pear trees\n\nPlanted in rows of twelve. Pruned in March, café rows.',
        ),
      ],
      hold,
    })
    const asked = conversation.ask('write it down')
    await flushPromises()

    expect(conversation.turns.value.at(-1)).toMatchObject({
      voice: 'doing',
      text: 'Write note',
      subject: 'Pear trees',
      aside: '68 characters',
      state: 'arriving',
    })

    release()
    await asked
  })
})

describe('a call that works on a file', () => {
  const getLine = async (path: string) => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [callTool('c1', 'Read note', { path })], hold })
    const asked = conversation.ask('what is here?')
    await flushPromises()
    const line = conversation.turns.value.find((turn) => turn.text === 'Read note')!
    const opens = conversation.getSourcePath(line.id)
    release()
    await asked
    return { line, opens }
  }

  it('makes the line one a person can press, and says which file it opens', async () => {
    const { line, opens } = await getLine('notes/Pear trees.md')

    expect(line.canOpen).toBe(true)
    expect(opens).toBe('notes/Pear trees.md')
  })

  it('leaves the line alone where the call works on no file', async () => {
    const { line, opens } = await getLine('')

    expect(line.canOpen).toBeUndefined()
    expect(opens).toBeNull()
  })
})

describe('a plan', () => {
  it('lists its entries with how far each is, and is replaced by the next plan', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [
        showPlan(
          { content: 'Read the orchard notes', status: acp.PlanEntryStatus.PENDING },
          { content: 'Write the list', status: acp.PlanEntryStatus.PENDING },
        ),
        showPlan(
          { content: 'Read the orchard notes', status: acp.PlanEntryStatus.COMPLETED },
          { content: 'Write the list', status: acp.PlanEntryStatus.IN_PROGRESS },
        ),
      ],
      hold,
    })
    const asked = conversation.ask('sort the orchard')
    await flushPromises()

    const plans = conversation.turns.value.filter((turn) => turn.voice === 'plan')
    expect(plans).toHaveLength(1)
    expect(plans[0]?.plan).toStrictEqual([
      { text: 'Read the orchard notes', status: 'done' },
      { text: 'Write the list', status: 'active' },
    ])
    expect(plans[0]?.state).toBe('arriving')

    release()
    await asked
    expect(conversation.turns.value.find((turn) => turn.voice === 'plan')?.state).toBe('settled')
  })
})

describe('giving up on an answer', () => {
  it('keeps what arrived, settles the line about work and says nothing about failing', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [say('Two '), callTool('c1', 'Read note')], hold })
    const asked = conversation.ask('q')
    await flushPromises()

    conversation.stop()
    release()
    await asked

    expect(getDrawnTurns(conversation)).toEqual([
      ['prompt', 'q', undefined],
      ['response', 'Two ', undefined],
      ['doing', 'Read note', 'settled'],
    ])
    expect(conversation.isAnswerPending.value).toBe(false)
  })

  it('settles the line about work at once', async () => {
    const { conversation, finish } = await askHeld([callTool('c1', 'Read note')])

    conversation.stop()

    expect(getDrawnTurns(conversation).slice(1)).toEqual([['doing', 'Read note', 'settled']])
    await finish()
  })

  it('says nothing about a task that breaks off afterwards', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({
      frames: [say('Before'), say('After')],
      delay: async (index) => {
        if (index === 0) return
        await hold
        throw new Error('transport broke')
      },
    })
    const asked = conversation.ask('q')
    await flushPromises()

    conversation.stop()
    release()
    await asked

    expect(getDrawnTurns(conversation).slice(1)).toEqual([['response', 'Before', undefined]])
  })

  it('does not say the agent returned nothing', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [], hold })
    const asked = conversation.ask('q')
    await flushPromises()

    conversation.stop()
    release()
    await asked

    expect(getDrawnTurns(conversation)).toEqual([['prompt', 'q', undefined]])
  })

  it('leaves a newer question working when the one given up on ends', async () => {
    const first = createHold()
    const second = createHold()
    const holds = [first.hold, second.hold]
    const { conversation } = open(() => ({ frames: [], hold: holds.shift()! }))
    const one = conversation.ask('one')
    await flushPromises()
    conversation.stop()
    const two = conversation.ask('two')
    await flushPromises()

    first.release()
    await one

    expect(conversation.isAnswerPending.value).toBe(true)
    second.release()
    await two
  })
})

describe('a window that is not visible', () => {
  /** A screen that never draws a frame, which is what a hidden window is. */
  const never: Paint = () => undefined

  it('shows the answer as it arrives, and takes the wait down with it', async () => {
    const { hold, release } = createHold()
    const { conversation } = open({ frames: [say('Two notes.')], hold }, never)
    const asked = conversation.ask('what is here?')
    await flushPromises()

    // The question with nothing under it is the failure this guards against.
    expect(conversation.turns.value.map((turn) => `${turn.voice}: ${turn.text}`)).toEqual([
      'prompt: what is here?',
      'response: Two notes.',
    ])

    release()
    await asked
  })
})

describe('the names of the turns', () => {
  it('count up from one question to the next, and never repeat', async () => {
    const { conversation } = open({
      frames: [callTool('c1', 'Read note'), endTool('c1'), say('Yes.')],
    })

    await conversation.ask('one')
    await conversation.ask('two')

    const ids = conversation.turns.value.map((turn) => turn.id)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('go on after restored turns without colliding', async () => {
    const { conversation } = open({ frames: [say('Fresh reply')] })
    conversation.turns.value = [
      { id: '0', voice: 'prompt', text: 'hey' },
      { id: '3', voice: 'response', text: 'Previous reply' },
    ]

    await conversation.ask('why so long?')

    expect(conversation.turns.value.map((turn) => [turn.voice, turn.text])).toEqual([
      ['prompt', 'hey'],
      ['response', 'Previous reply'],
      ['prompt', 'why so long?'],
      ['response', 'Fresh reply'],
    ])
    expect(conversation.turns.value[2]?.id).toBe('1')
    expect(conversation.turns.value[3]?.id).toBe('4')
  })
})
