/**
 * The agent asked through the real connection call client of a ConnectionCallService held in memory, which answers
 * the operation acp.task of the shell with the frames of a made-up agent, and whose PluginHealthService holds the
 * health items it is given.
 */
import { describe, expect, it, onTestFinished, vi } from 'vitest'
import { Code, ConnectError } from '@connectrpc/connect'
import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf'
import {
  createBearerTransport,
  createHealthClient,
  createPluginHealthRpc,
} from '@numen/core-client'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import { acp } from '@numen/plugin-sdk/contracts'
import { createAgentClients } from '@/shared/api/clients'
import { formatErrorCode, setFailureLog } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import type { AgentScreenContext, LiveTurn } from '../lib/chat'
import { createAgentApi } from './agent'

type CallRequest = Parameters<NonNullable<NonNullable<CoreAnswers['connectionCalls']>['call']>>[0]
type UndoChangeSet = NonNullable<NonNullable<CoreAnswers['history']>['undoChangeSet']>
type UndoRequest = Parameters<UndoChangeSet>[0]

// The values of Priority, ErrorCode, FailureReason and HealthSeverity of numen.v1, which a window reads through @numen/core-client
// only.
const INTERACTIVE = 1
const NO_CONNECTION = 21
const NOT_FOUND = 1
const ALL_FAILED = 22
const STOPPED = 23
const REJECTED_KEY = 1
const PAYMENT_REQUIRED = 2
const RATE_LIMITED = 3
const UNAVAILABLE = 4
const SEVERITY_ERROR = 3

const LIMIT = {
  pluginId: 'md.numen.compute',
  key: 'limit',
  severity: SEVERITY_ERROR,
  text: 'Monthly limit reached until 1 January 2027',
  detail: '',
}

const LIMITED = {
  frame: {
    case: 'failure' as const,
    value: {
      error: ALL_FAILED,
      detail: '',
      failures: [{ connectionName: 'Numen agent', reason: 'limit', code: RATE_LIMITED }],
    },
  },
}

const HERON = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }
const QUESTION = { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON }

const toFrame = (update: MessageInitShape<typeof acp.TaskFrameSchema>['update']) => ({
  frame: {
    case: 'data' as const,
    value: toBinary(acp.TaskFrameSchema, create(acp.TaskFrameSchema, { update })),
  },
})

const DONE = {
  frame: {
    case: 'done' as const,
    value: toBinary(
      acp.TaskDoneSchema,
      create(acp.TaskDoneSchema, { stopReason: acp.StopReason.END_TURN }),
    ),
  },
}

const WRITE = create(acp.ToolCallSchema, {
  toolCallId: 'one',
  title: 'note_write',
  kind: acp.ToolKind.EDIT,
  content: ['Seeds 2027'],
  locations: [{ path: 'Plans/Seeds 2027.md' }],
})

const READ = create(acp.ToolCallSchema, {
  toolCallId: 'two',
  title: 'note_read',
  kind: acp.ToolKind.READ,
})

function createAgentCore(
  frames: readonly object[],
  onFrame: (index: number) => void = () => undefined,
  healthItems: readonly (typeof LIMIT)[] = [],
  undoChangeSet: UndoChangeSet = () => ({ undone: [], kept: [] }),
) {
  const calls: CallRequest[] = []
  const undos: UndoRequest[] = []
  const listChanges = vi.fn(() => ({ error: NOT_FOUND }))
  const transport = createCoreTransport({
    connectionCalls: {
      call: async function* (request) {
        calls.push(request)
        for (const [index, frame] of frames.entries()) {
          onFrame(index)
          yield frame
        }
      },
      listRows: () => ({
        rows: [
          { connectionId: 'other', fields: [] },
          {
            connectionId: 'numen-agent',
            connectionName: 'Numen agent',
            options: {},
            fields: [{ key: 'model', title: 'Model', optionsFrom: 'llm.models' }],
          },
        ],
      }),
      listRowOptions: (request) => ({
        options:
          request.connectionId === 'numen-agent' && request.field === 'model'
            ? [
                { value: 'example/heron', title: 'Heron' },
                { value: 'example/wren', title: 'Wren' },
              ]
            : [],
      }),
    },
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        yield { items: [...healthItems] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
    history: {
      listChanges,
      undoChangeSet: (request, context) => {
        undos.push(request)
        return undoChangeSet(request, context)
      },
    },
  })
  const health = createHealthClient(createPluginHealthRpc(transport))
  // The line the app gives the agent: the text of the limit item of Numen Compute in the first answer.
  const readLimitLine = async (): Promise<string | undefined> => {
    const stop = new AbortController()
    for await (const items of health.watchHealth(stop.signal)) {
      stop.abort()
      return items.find((item) => item.pluginId === LIMIT.pluginId && item.key === LIMIT.key)?.text
    }
    return undefined
  }
  return {
    calls,
    undos,
    listChanges,
    agent: createAgentApi(createAgentClients(transport), readLimitLine),
  }
}

describe('the agent of the core', () => {
  it('runs the task of the shell for the chat and the vault, with the model chosen', async () => {
    const core = createAgentCore([DONE])
    const earlier = acp.createEarlierTurn('What is planted?', 'Beans')
    await core.agent.ask({ ...QUESTION, earlier }, () => undefined)

    const [call] = core.calls
    expect(call).toMatchObject({
      pluginId: 'app',
      operation: 'acp.task',
      priority: INTERACTIVE,
      preferredRow: {
        connectionId: 'numen-agent',
        options: { model: 'example/heron' },
        isExclusive: true,
      },
    })
    expect(fromBinary(acp.TaskRequestSchema, call!.payload)).toMatchObject({
      prompt: 'Add peas',
      history: earlier,
      conversation: 'march',
      vaultId: 'garden',
      toolContext: { 'app/chatId': 'march' },
    })
  })

  it('sends the Plex path separately from the message and attachments', async () => {
    const core = createAgentCore([DONE])
    await core.agent.ask(
      {
        text: 'Add a child note',
        chatId: 'march',
        vaultId: 'garden',
        model: HERON,
        screen: { kind: 'plex', notePath: 'Beds/Compost.md' },
      },
      () => undefined,
    )

    expect(fromBinary(acp.TaskRequestSchema, core.calls[0]!.payload)).toMatchObject({
      prompt: 'Add a child note',
      contextNotes: [],
      toolContext: { 'app/screen': '{"kind":"plex","notePath":"Beds/Compost.md"}' },
    })
  })

  it.each([
    ['  ', '  Second'],
    ['First', 'First\n\nSecond'],
    [' First ', ' First \n\nSecond'],
  ])('separates consecutive messages after %j', async (first, text) => {
    const core = createAgentCore([
      toFrame({ case: 'agentMessageChunk', value: { messageId: 'one', text: first } }),
      toFrame({ case: 'agentMessageChunk', value: { messageId: 'two', text: 'Second' } }),
      DONE,
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: true,
      value: { text },
    })
  })

  it('ignores progress updates until the write completes and measures the first visible text', async () => {
    const update = (status: acp.ToolCallStatus) =>
      toFrame({ case: 'toolCallUpdate', value: { toolCallId: 'one', status } })
    const clock = vi.spyOn(performance, 'now').mockReturnValue(100)
    onTestFinished(() => clock.mockRestore())
    const core = createAgentCore(
      [
        toFrame({ case: 'toolCall', value: WRITE }),
        update(acp.ToolCallStatus.IN_PROGRESS),
        update(acp.ToolCallStatus.COMPLETED),
        toFrame({ case: 'agentMessageChunk', value: { text: ' ' } }),
        toFrame({ case: 'agentMessageChunk', value: { text: 'Done' } }),
        DONE,
      ],
      (index) => clock.mockReturnValue(110 + index * 10),
    )
    await core.agent.ask(QUESTION, () => undefined)
    expect(performance.getEntriesByName('numen.agent.first-write-duration')).toMatchObject([
      { startTime: 110, duration: 20 },
    ])
    expect(performance.getEntriesByName('numen.agent.post-tool-first-text')).toMatchObject([
      { startTime: 130, duration: 20 },
    ])
  })

  it('records the end of a failed tool before measuring the next text', async () => {
    const update = (toolCallId: string, status: acp.ToolCallStatus) =>
      toFrame({ case: 'toolCallUpdate', value: { toolCallId, status } })
    const clock = vi.spyOn(performance, 'now').mockReturnValue(100)
    onTestFinished(() => clock.mockRestore())
    const core = createAgentCore(
      [
        toFrame({ case: 'toolCall', value: WRITE }),
        update('one', acp.ToolCallStatus.COMPLETED),
        toFrame({ case: 'toolCall', value: READ }),
        update('two', acp.ToolCallStatus.FAILED),
        toFrame({ case: 'agentMessageChunk', value: { text: 'Done' } }),
        DONE,
      ],
      (index) => clock.mockReturnValue(110 + index * 10),
    )
    await core.agent.ask(QUESTION, () => undefined)
    expect(performance.getEntriesByName('numen.agent.post-tool-first-text')).toMatchObject([
      { startTime: 140, duration: 10 },
    ])
  })

  it('skips the change history for a completed read', async () => {
    const core = createAgentCore([
      toFrame({ case: 'toolCall', value: READ }),
      toFrame({
        case: 'toolCallUpdate',
        value: { toolCallId: 'two', status: acp.ToolCallStatus.COMPLETED },
      }),
      DONE,
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: true,
      value: { text: '' },
    })
    expect(core.listChanges).not.toHaveBeenCalled()
  })

  const SCREENS: readonly AgentScreenContext[] = [
    { kind: 'note', notePath: 'Beds/Compost.md' },
    { kind: 'recording', filePath: 'Talks/Pruning.m4a' },
    { kind: 'note', notePath: 'Beds/Compost.md', isPrevious: true },
    { kind: 'recording', filePath: 'Talks/Pruning.m4a', isPrevious: true },
    { kind: 'plex', notePath: 'Beds/Compost.md', isPrevious: true },
  ]

  it.each(SCREENS)('sends the screen %j with the message', async (screen) => {
    const core = createAgentCore([DONE])
    await core.agent.ask(
      { text: 'Add a list', chatId: 'march', vaultId: 'garden', model: HERON, screen },
      () => undefined,
    )

    const { toolContext } = fromBinary(acp.TaskRequestSchema, core.calls[0]!.payload)
    expect(JSON.parse(toolContext['app/screen'] ?? 'null')).toStrictEqual(screen)
  })

  it('shows each step and the text as they arrive, and answers with the text and the run that changed a note', async () => {
    const core = createAgentCore([
      toFrame({ case: 'toolCall', value: READ }),
      toFrame({ case: 'toolCall', value: WRITE }),
      toFrame({
        case: 'toolCallUpdate',
        value: { toolCallId: 'one', status: acp.ToolCallStatus.COMPLETED },
      }),
      toFrame({ case: 'agentMessageChunk', value: { text: 'Added ' } }),
      toFrame({ case: 'agentMessageChunk', value: { text: 'peas' } }),
      DONE,
    ])
    const shown: LiveTurn[] = []

    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      (live) => shown.push(live),
    )

    expect(shown).toStrictEqual([
      { step: 'note read', text: '', isRunning: true },
      { step: 'note write Seeds 2027', text: '', isRunning: true },
      { step: 'note write Seeds 2027', text: '', isRunning: true },
      { step: '', text: 'Added ', isRunning: true },
      { step: '', text: 'Added peas', isRunning: true },
      { step: '', text: 'Added peas', isRunning: false },
    ])
    const run = fromBinary(acp.TaskRequestSchema, core.calls[0]!.payload).toolContext['app/run']
    expect(run).toBeTruthy()
    expect(reply).toStrictEqual({
      ok: true,
      value: {
        text: 'Added peas',
        run,
      },
    })
  })

  it('starts a new paragraph for the text the agent writes after a tool call', async () => {
    const say = (messageId: string, text: string) =>
      toFrame({ case: 'agentMessageChunk', value: { messageId, text } })
    const core = createAgentCore([
      say('message-1', 'I will read '),
      say('message-1', 'the list. '),
      toFrame({ case: 'toolCall', value: READ }),
      say('message-2', '### Seeds'),
      say('message-2', ' to buy'),
      DONE,
    ])

    const shown: string[] = []
    const reply = await core.agent.ask(
      { text: 'What to buy?', chatId: 'march', vaultId: 'garden', model: HERON },
      (live) => shown.push(live.text),
    )

    expect(shown).toStrictEqual([
      'I will read ',
      'I will read the list. ',
      'I will read the list. ',
      'I will read the list. \n\n### Seeds',
      'I will read the list. \n\n### Seeds to buy',
      'I will read the list. \n\n### Seeds to buy',
    ])
    expect(reply).toStrictEqual({
      ok: true,
      value: { text: 'I will read the list. \n\n### Seeds to buy' },
    })
  })

  it('names the run of a reply that changed a note and then failed, so the change can be undone', async () => {
    const core = createAgentCore(
      [
        toFrame({ case: 'toolCall', value: WRITE }),
        toFrame({
          case: 'toolCallUpdate',
          value: { toolCallId: 'one', status: acp.ToolCallStatus.COMPLETED },
        }),
        LIMITED,
      ],
      undefined,
      [LIMIT],
    )

    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )

    const run = fromBinary(acp.TaskRequestSchema, core.calls[0]!.payload).toolContext['app/run']
    expect(reply).toStrictEqual({
      ok: true,
      value: {
        text: LIMIT.text,
        run,
      },
    })
  })

  it('uses the reserved run for the agent and the undo of its changes', async () => {
    const core = createAgentCore([DONE])
    const runId = '11111111-1111-4111-8111-111111111111'
    await core.agent.ask(
      {
        text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON, runId,
        savedTurn: { parentId: 'previous', answerId: 'current' },
      },
      () => undefined,
    )
    const request = fromBinary(acp.TaskRequestSchema, core.calls[0]!.payload)
    expect(request.toolContext['app/run']).toBe(runId)
    expect(request.toolContext['app/chatId']).toBe('march')
    expect(request.savedTurn).toMatchObject({ parentId: 'previous', answerId: 'current' })
  })

  it('names each question by a run of its own', async () => {
    const core = createAgentCore([DONE])
    const question = { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON }
    await core.agent.ask(question, () => undefined)
    await core.agent.ask(question, () => undefined)

    const runs = core.calls.map(
      (call) => fromBinary(acp.TaskRequestSchema, call.payload).toolContext['app/run'],
    )
    expect(runs[0]).toBeTruthy()
    expect(runs[1]).toBeTruthy()
    expect(runs[0]).not.toBe(runs[1])
  })

  it('undoes a run in its vault through the history of the core, and lists the notes undone and kept', async () => {
    const core = createAgentCore([], undefined, [], () => ({
      undone: ['Plans/Seeds 2027.md'],
      kept: ['Beds/Compost.md'],
    }))

    const undone = await core.agent.undo('garden', 'run-seeds')

    expect(core.undos).toMatchObject([{ vaultId: 'garden', changeSet: 'run-seeds' }])
    expect(undone).toStrictEqual({
      ok: true,
      value: { undone: ['Plans/Seeds 2027.md'], kept: ['Beds/Compost.md'] },
    })
  })

  it('says why a run could not be undone', async () => {
    const core = createAgentCore([], undefined, [], () => ({ error: NOT_FOUND }))

    const undone = await core.agent.undo('garden', 'run-seeds')

    expect(undone).toStrictEqual({ ok: false, error: formatErrorCode(NOT_FOUND) })
  })

  it('says in a sentence that the changes were not undone when the core does not answer the undo', async () => {
    // The answer of the local server of the phone to a service it does not serve.
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('404 page not found\n', { status: 404 })),
    )
    onTestFinished(() => {
      vi.unstubAllGlobals()
    })
    const agent = createAgentApi(
      createAgentClients(createBearerTransport('http://127.0.0.1:41234', 't0ken')),
      async () => undefined,
    )

    const undone = await agent.undo('garden', 'run-seeds')

    expect(undone).toStrictEqual({ ok: false, error: 'The changes could not be undone' })
  })

  it('answers with no change when the call that would change a note failed', async () => {
    const core = createAgentCore([
      toFrame({ case: 'toolCall', value: WRITE }),
      toFrame({
        case: 'toolCallUpdate',
        value: { toolCallId: 'one', status: acp.ToolCallStatus.FAILED },
      }),
      toFrame({ case: 'agentMessageChunk', value: { text: 'Could not write' } }),
      DONE,
    ])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({ ok: true, value: { text: 'Could not write' } })
    expect(performance.getEntriesByName('numen.agent.request-first-write')).toEqual([])
    expect(performance.getEntriesByName('numen.agent.post-tool-first-text')).toEqual([])
  })

  it('measures the first tool, successful write and later text from separate events', async () => {
    const change = (toolCallId: string) =>
      toFrame({
        case: 'toolCallUpdate',
        value: { toolCallId, status: acp.ToolCallStatus.COMPLETED },
      })
    const text = (body: string) => toFrame({ case: 'agentMessageChunk', value: { text: body } })
    const clock = vi.spyOn(performance, 'now').mockReturnValue(100)
    const times = [110, 112, 129, 131, 132, 133, 137, 145, 146, 150]
    const core = createAgentCore(
      [
        toFrame({ case: 'toolCall', value: READ }),
        change('two'),
        toFrame({ case: 'toolCall', value: WRITE }),
        change('one'),
        text(' '),
        toFrame({ case: 'toolCall', value: READ }),
        change('two'),
        text('Added'),
        text(' peas'),
        DONE,
      ],
      (index) => clock.mockReturnValue(times[index] ?? 150),
    )

    try {
      await core.agent.ask(
        { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
        () => undefined,
      )
      const measures = [
        ['request-first-tool', 100, 10],
        ['request-first-write', 100, 31],
        ['first-write-duration', 129, 2],
        ['post-tool-first-text', 137, 8],
      ] as const
      for (const [phase, startTime, duration] of measures) {
        const name = `numen.agent.${phase}`
        expect(performance.getEntriesByName(name)).toMatchObject([
          { name, startTime, duration, detail: null },
        ])
      }
    } finally {
      clock.mockRestore()
    }
  })

  it('says that no connection answers the agent', async () => {
    const core = createAgentCore([
      {
        frame: {
          case: 'failure',
          value: { error: NO_CONNECTION, detail: '', failures: [] },
        },
      },
    ])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({ ok: false, error: 'No connection answers the agent' })
  })

  it('reports a stopped task without a row failure as a partial reply', async () => {
    const core = createAgentCore([
      toFrame({ case: 'agentMessageChunk', value: { text: 'Added' } }),
      { frame: { case: 'failure', value: { error: STOPPED, detail: '', failures: [] } } },
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: true,
      value: { text: 'Added', isStopped: true },
    })
  })

  it('keeps the text of a canceled task', async () => {
    const core = createAgentCore([
      toFrame({ case: 'agentMessageChunk', value: { text: 'Added' } }),
      {
        frame: {
          case: 'done',
          value: toBinary(
            acp.TaskDoneSchema,
            create(acp.TaskDoneSchema, { stopReason: acp.StopReason.CANCELED }),
          ),
        },
      },
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: true,
      value: { text: 'Added', isStopped: true },
    })
  })

  it('clears the live reply when the stream fails before its terminal frame', async () => {
    const core = createAgentCore([toFrame({ case: 'agentMessageChunk', value: { text: 'Added' } })])
    const show = vi.fn()
    expect(await core.agent.ask(QUESTION, show)).toMatchObject({ ok: false })
    expect(show).toHaveBeenLastCalledWith({ text: '', step: '', isRunning: false })
  })

  it('logs the row failure and uses the last reason for the message', async () => {
    const log = vi.fn()
    setFailureLog(log)
    onTestFinished(() => setFailureLog(() => undefined))
    const core = createAgentCore([
      {
        frame: {
          case: 'failure',
          value: {
            error: ALL_FAILED,
            detail: '',
            failures: [
              { connectionName: 'First', reason: 'offline', code: UNAVAILABLE },
              { connectionName: 'Second', reason: 'signed out', code: REJECTED_KEY },
            ],
          },
        },
      },
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: false,
      error: t('chat.notSignedIn'),
    })
    expect(log).toHaveBeenCalledWith(expect.stringContaining('offline; signed out'))
  })

  it('uses the default error for a failure without a row reason', async () => {
    const core = createAgentCore([
      { frame: { case: 'failure', value: { error: ALL_FAILED, detail: '', failures: [] } } },
    ])
    expect(await core.agent.ask(QUESTION, () => undefined)).toStrictEqual({
      ok: false,
      error: t('chat.notStarted'),
    })
  })

  it('says that the model did not answer when the row gives a reason of its own', async () => {
    const core = createAgentCore([
      {
        frame: {
          case: 'failure',
          value: {
            error: ALL_FAILED,
            detail: '',
            failures: [
              {
                connectionName: 'Numen agent',
                reason: 'the model Heron is not served',
                code: UNAVAILABLE,
              },
            ],
          },
        },
      },
    ])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({ ok: false, error: 'The model did not answer. Try again.' })
  })

  it('says in a sentence that the model did not answer when the row names no other reason', async () => {
    for (const error of [ALL_FAILED, STOPPED]) {
      const core = createAgentCore([
        {
          frame: {
            case: 'failure',
            value: {
              error,
              detail: 'Numen agent: unavailable',
              failures: [
                { connectionName: 'Numen agent', reason: 'unavailable', code: UNAVAILABLE },
              ],
            },
          },
        },
      ])
      const reply = await core.agent.ask(
        { text: 'Tag Seeds 2027 with garden', chatId: 'march', vaultId: 'garden', model: HERON },
        () => undefined,
      )
      expect(reply).toStrictEqual({ ok: false, error: 'The model did not answer. Try again.' })
    }
  })

  it('says that the agent stopped at its step limit after what it answered so far', async () => {
    const stepLimit = {
      frame: {
        case: 'done' as const,
        value: toBinary(
          acp.TaskDoneSchema,
          create(acp.TaskDoneSchema, { stopReason: acp.StopReason.MAX_TURN_REQUESTS }),
        ),
      },
    }
    const failedWrite = [
      toFrame({ case: 'toolCall', value: WRITE }),
      toFrame({
        case: 'toolCallUpdate',
        value: { toolCallId: 'one', status: acp.ToolCallStatus.FAILED },
      }),
    ]
    const question = {
      text: 'Tag Seeds 2027 with garden',
      chatId: 'march',
      vaultId: 'garden',
      model: HERON,
    }

    const silent = await createAgentCore([...failedWrite, stepLimit]).agent.ask(
      question,
      () => undefined,
    )
    const said = await createAgentCore([
      toFrame({ case: 'agentMessageChunk', value: { text: 'Trying the tag again.' } }),
      ...failedWrite,
      stepLimit,
    ]).agent.ask(question, () => undefined)

    expect(silent).toStrictEqual({
      ok: true,
      value: { text: 'The agent stopped after reaching its step limit.' },
    })
    expect(said).toStrictEqual({
      ok: true,
      value: { text: 'Trying the tag again.\n\nThe agent stopped after reaching its step limit.' },
    })
  })

  it('says that the answer reached the length limit after what it answered so far', async () => {
    const reply = await createAgentCore([
      toFrame({ case: 'agentMessageChunk', value: { text: 'Sow the peas in' } }),
      {
        frame: {
          case: 'done',
          value: toBinary(
            acp.TaskDoneSchema,
            create(acp.TaskDoneSchema, { stopReason: acp.StopReason.MAX_TOKENS }),
          ),
        },
      },
    ]).agent.ask(
      { text: 'When do I sow?', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )

    expect(reply).toStrictEqual({
      ok: true,
      value: { text: 'Sow the peas in\n\nThe answer reached the length limit of the model.' },
    })
  })

  it('says that the model needs a subscription when Numen Compute refuses it without one', async () => {
    const core = createAgentCore([
      {
        frame: {
          case: 'failure',
          value: {
            error: ALL_FAILED,
            detail: '',
            failures: [
              { connectionName: 'Numen agent', reason: 'payment required', code: PAYMENT_REQUIRED },
            ],
          },
        },
      },
    ])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({
      ok: false,
      error: 'This model needs a subscription',
    })
  })

  it('says until when the monthly limit is reached', async () => {
    const core = createAgentCore([LIMITED], undefined, [LIMIT])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({
      ok: false,
      error: 'Monthly limit reached until 1 January 2027',
    })
  })

  it('says that the limit is reached with no date when Compute reports no limit', async () => {
    const core = createAgentCore([LIMITED])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({ ok: false, error: 'Limit reached' })
  })

  it('lists the models of the agent in the order its row gives them', async () => {
    const core = createAgentCore([])
    expect(await core.agent.listModels()).toStrictEqual({
      ok: true,
      value: [HERON, { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' }],
    })
  })

  it('reports a missing model row separately from a failed connection to the core', async () => {
    const log = vi.fn()
    setFailureLog(log)
    onTestFinished(() => setFailureLog(() => undefined))
    const transport = createCoreTransport({
      connectionCalls: {
        listRows: () => ({
          rows: [
            {
              connectionId: HERON.connectionId,
              fields: [{ key: 'model', optionsFrom: 'llm.models' }],
            },
          ],
        }),
        listRowOptions: () => ({ error: NOT_FOUND }),
      },
    })
    const agent = createAgentApi(createAgentClients(transport), async () => undefined)
    expect(await agent.listModels()).toStrictEqual({ ok: false, error: t('chat.notStarted') })
    expect(log).toHaveBeenCalledWith(formatErrorCode(NO_CONNECTION))

    const offline = createCoreTransport({
      connectionCalls: {
        listRows: () => {
          throw new ConnectError('offline', Code.Unavailable)
        },
      },
    })
    const unavailable = createAgentApi(createAgentClients(offline), async () => undefined)
    expect(await unavailable.listModels()).toStrictEqual({
      ok: false,
      error: 'Numen is busy; try again',
    })
  })
})
