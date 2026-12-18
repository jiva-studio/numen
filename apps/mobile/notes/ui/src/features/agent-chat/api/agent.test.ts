/**
 * The agent asked through the real connection call client of a ConnectionCallService held in memory, which answers
 * the operation acp.task of the shell with the frames of a made-up agent.
 */
import { describe, expect, it, vi } from 'vitest'
import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import { acp } from '@numen/plugin-sdk/contracts'
import { createMobileClients } from '@/shared/api/clients'
import type { LiveTurn } from '../lib/chat'
import { createAgentApi } from './agent'

type CallRequest = Parameters<NonNullable<NonNullable<CoreAnswers['connectionCalls']>['call']>>[0]

// The values of ErrorCode and FailureReason of numen.v1, which a window reads through @numen/core-client only.
const NO_CONNECTION = 21
const ALL_FAILED = 22
const RATE_LIMITED = 3

const HERON = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }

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
) {
  const calls: CallRequest[] = []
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
  })
  return {
    calls,
    agent: createAgentApi(createMobileClients(transport).connectionCalls),
  }
}

describe('the agent of the core', () => {
  it('runs the task of the shell for the chat and the vault, with the model chosen', async () => {
    const core = createAgentCore([DONE])
    await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )

    const [call] = core.calls
    expect(call).toMatchObject({
      pluginId: 'app',
      operation: 'acp.task',
      preferredRow: { connectionId: 'numen-agent', options: { model: 'example/heron' } },
    })
    expect(fromBinary(acp.TaskRequestSchema, call!.payload)).toMatchObject({
      prompt: 'Add peas',
      conversation: 'march',
      vaultId: 'garden',
      toolContext: {},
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

  it('reports an empty model list without calling the agent', async () => {
    const core = createAgentCore([DONE])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: null },
      () => undefined,
    )

    expect(reply).toStrictEqual({ ok: false, error: 'No models available' })
    expect(core.calls).toStrictEqual([])
  })

  it('shows each step and the text as they arrive, and answers with what the agent changed', async () => {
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
    expect(reply).toStrictEqual({
      ok: true,
      value: { text: 'Added peas', action: 'note write Seeds 2027', path: 'Plans/Seeds 2027.md' },
    })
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

  it('says that the limit of Numen Compute is reached', async () => {
    const limited = {
      connectionName: 'Numen agent',
      reason: 'limit',
      code: RATE_LIMITED,
    }
    const core = createAgentCore([
      {
        frame: {
          case: 'failure',
          value: { error: ALL_FAILED, detail: '', failures: [limited] },
        },
      },
    ])
    const reply = await core.agent.ask(
      { text: 'Add peas', chatId: 'march', vaultId: 'garden', model: HERON },
      () => undefined,
    )
    expect(reply).toStrictEqual({ ok: false, error: 'The limit of Numen Compute is reached' })
  })

  it('lists the models of the agent in the order its row gives them', async () => {
    const core = createAgentCore([])
    expect(await core.agent.listModels()).toStrictEqual({
      ok: true,
      value: [HERON, { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' }],
    })
  })
})
