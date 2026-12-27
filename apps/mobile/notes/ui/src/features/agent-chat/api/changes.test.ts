/**
 * The changes a reply of the agent reports: its tool calls arrive as the Numen agent of the phone sends them, every
 * write as an edit and only some with a path, and the history of the core answers what the calls wrote.
 */
import { describe, expect, it, vi } from 'vitest'
import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf'
import { HISTORY_SOURCE } from '@numen/core-client'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import { acp } from '@numen/plugin-sdk/contracts'
import { createAgentClients } from '@/shared/api/clients'
import { createHistoryChanges, type HistoryWrite } from '@/shared/testing/historyWire'
import { createAgentApi } from './agent'

const HERON = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }

const QUESTION = { text: 'Tidy up', chatId: 'march', vaultId: 'garden', model: HERON }

// The values of ErrorCode and FailureReason of numen.v1.
const ALL_FAILED = 22
const RATE_LIMITED = 3

interface Call {
  readonly title: string
  readonly path?: string
  readonly writes?: readonly HistoryWrite[]
  readonly status?: acp.ToolCallStatus
}

type ListChanges = NonNullable<NonNullable<CoreAnswers['history']>['listChanges']>

type Ending = 'done' | 'limit' | 'lost'

const write = (path: string): HistoryWrite => ({ kind: 'write', path })

const move = (pathBefore: string, path: string): HistoryWrite => ({
  kind: 'move',
  path,
  pathBefore,
})

const remove = (path: string): HistoryWrite => ({
  kind: 'remove',
  path: `.trash/${path}`,
  pathBefore: path,
})

const writeNote = (path: string): Call => ({ title: 'Write Note', path, writes: [write(path)] })

const toFrame = (update: MessageInitShape<typeof acp.TaskFrameSchema>['update']) => ({
  frame: {
    case: 'data' as const,
    value: toBinary(acp.TaskFrameSchema, create(acp.TaskFrameSchema, { update })),
  },
})

const startCall = ({ title, path }: Call, toolCallId: string) =>
  toFrame({
    case: 'toolCall',
    value: {
      toolCallId,
      title,
      kind: acp.ToolKind.EDIT,
      status: acp.ToolCallStatus.IN_PROGRESS,
      content: [path ?? ''],
      locations: path ? [{ path }] : [],
    },
  })

const LIMIT_REACHED = {
  frame: {
    case: 'failure' as const,
    value: {
      error: ALL_FAILED,
      detail: '',
      failures: [{ connectionName: 'Numen agent', reason: 'limit', code: RATE_LIMITED }],
    },
  },
}

const DONE = {
  frame: {
    case: 'done' as const,
    value: toBinary(
      acp.TaskDoneSchema,
      create(acp.TaskDoneSchema, { stopReason: acp.StopReason.END_TURN }),
    ),
  },
}

function createCore(calls: readonly Call[], ending: Ending = 'done') {
  const runs: string[] = []
  const written: HistoryWrite[] = []
  const listChanges = vi.fn<ListChanges>(() => ({
    changes: createHistoryChanges(runs[0] ?? '', written),
  }))
  const answers = {
    connectionCalls: {
      call: async function* (request: { payload: Uint8Array }) {
        const run = fromBinary(acp.TaskRequestSchema, request.payload).toolContext['app/run'] ?? ''
        runs.push(run)
        for (const [at, call] of calls.entries()) {
          const toolCallId = `call-${at}`
          yield startCall(call, toolCallId)
          written.push(...(call.writes ?? []))
          const status = call.status ?? acp.ToolCallStatus.COMPLETED
          if (status !== acp.ToolCallStatus.IN_PROGRESS)
            yield toFrame({ case: 'toolCallUpdate', value: { toolCallId, status } })
        }
        if (ending === 'lost') return
        yield toFrame({ case: 'agentMessageChunk', value: { text: 'Tidied up' } })
        yield ending === 'limit' ? LIMIT_REACHED : DONE
      },
    },
    history: { listChanges },
  }
  return { answers, listChanges, runs }
}

const askOver = (answers: Parameters<typeof createCoreTransport>[0]) =>
  createAgentApi(createAgentClients(createCoreTransport(answers)), async () => undefined).ask(
    QUESTION,
    () => undefined,
  )

async function getChanges(calls: readonly Call[]) {
  const reply = await askOver(createCore(calls).answers)
  return reply.ok ? reply.value.changes : reply.error
}

describe('the changes of a reply', () => {
  it('names each changed note once, in the order of the first change, with the run that undoes them', async () => {
    const core = createCore([writeNote('Seeds.md'), writeNote('Beds.md'), writeNote('Seeds.md')])

    const reply = await askOver(core.answers)

    expect(core.runs[0]).toBeTruthy()
    expect(reply).toEqual({
      ok: true,
      value: {
        text: 'Tidied up',
        run: core.runs[0],
        changes: [{ path: 'Seeds.md' }, { path: 'Beds.md' }],
      },
    })
  })

  it('names every note of a call that gives no path', async () => {
    const changes = await getChanges([
      { title: 'Rename tag', writes: [write('Seeds.md'), write('Beds.md')] },
      { title: 'Create Note', writes: [{ kind: 'create', path: 'Plans/Peas.md' }] },
    ])
    expect(changes).toEqual([{ path: 'Seeds.md' }, { path: 'Beds.md' }, { path: 'Plans/Peas.md' }])
  })

  it('names a renamed and moved note by its path now, and the note whose link followed it', async () => {
    const changes = await getChanges([
      writeNote('Seeds.md'),
      {
        title: 'Rename Note',
        path: 'Seeds.md',
        writes: [move('Seeds.md', 'Seed list.md'), write('Beds.md')],
      },
      { title: 'Move Notes', writes: [move('Seed list.md', 'Plans/Seed list.md')] },
    ])
    expect(changes).toEqual([{ path: 'Plans/Seed list.md' }, { path: 'Beds.md' }])
  })

  it('names a note deleted after an edit as deleted, by the path it had', async () => {
    const changes = await getChanges([
      writeNote('Plans/Old list.md'),
      writeNote('Seeds.md'),
      { title: 'Remove Notes', writes: [remove('Plans/Old list.md'), remove('Beds.md')] },
    ])
    expect(changes).toEqual([
      { path: 'Plans/Old list.md', isDeleted: true },
      { path: 'Seeds.md' },
      { path: 'Beds.md', isDeleted: true },
    ])
  })

  it('names a note made again after it was deleted as changed', async () => {
    const changes = await getChanges([
      { title: 'Remove Notes', writes: [remove('Seeds.md')] },
      { title: 'Create Note', writes: [{ kind: 'create', path: 'Seeds.md' }] },
    ])
    expect(changes).toEqual([{ path: 'Seeds.md' }])
  })

  it('names a moved note and a new note at its old path', async () => {
    const changes = await getChanges([
      { title: 'Move Notes', writes: [move('Seeds.md', 'Plans/Seeds.md')] },
      { title: 'Create Note', writes: [{ kind: 'create', path: 'Seeds.md' }] },
    ])
    expect(changes).toEqual([{ path: 'Plans/Seeds.md' }, { path: 'Seeds.md' }])
  })

  it('names every note of a run longer than one page of the history', async () => {
    const paths = Array.from({ length: 450 }, (_, at) => `Beds/Bed ${at + 1}.md`)
    const core = createCore([{ title: 'Rename tag' }])
    const answerPage = (from: number, to: number) => () => ({
      changes: createHistoryChanges(core.runs[0] ?? '', paths.slice(from - 1, to).map(write), from),
    })
    core.listChanges
      .mockImplementationOnce(answerPage(251, 450))
      .mockImplementationOnce(answerPage(51, 250))
      .mockImplementationOnce(answerPage(1, 50))

    const reply = await askOver(core.answers)

    expect(reply).toMatchObject({ ok: true, value: { changes: paths.map((path) => ({ path })) } })
    expect(core.listChanges.mock.calls.map(([{ before, limit }]) => ({ before, limit }))).toEqual([
      { before: 0n, limit: 200 },
      { before: 251n, limit: 200 },
      { before: 51n, limit: 200 },
    ])
  })

  it('asks for the changes of the agent in the vault and leaves out those of other runs', async () => {
    const core = createCore([writeNote('Seeds.md')])
    core.listChanges.mockImplementation(() => ({
      changes: [
        ...createHistoryChanges(core.runs[0] ?? '', [write('Seeds.md')], 2),
        ...createHistoryChanges('run-before', [write('Beds.md')]),
      ],
    }))

    const reply = await askOver(core.answers)

    expect(reply).toMatchObject({ ok: true, value: { changes: [{ path: 'Seeds.md' }] } })
    expect(core.listChanges.mock.calls.map(([{ vaultId, source }]) => ({ vaultId, source }))).toEqual(
      [{ vaultId: 'garden', source: HISTORY_SOURCE.AGENT }],
    )
  })

  it.each([
    ['failed', acp.ToolCallStatus.FAILED],
    ['wrote nothing', acp.ToolCallStatus.COMPLETED],
  ])('reports no change and nothing to undo when the call %s', async (_, status) => {
    const { answers } = createCore([{ title: 'Add tags', status }])
    expect(await askOver(answers)).toEqual({ ok: true, value: { text: 'Tidied up' } })
  })

  it('can be undone with no note named when the history cannot be read', async () => {
    const { answers, runs } = createCore([writeNote('Seeds.md')])

    const reply = await askOver({ connectionCalls: answers.connectionCalls })

    expect(reply).toEqual({ ok: true, value: { text: 'Tidied up', run: runs[0] } })
  })

  it.each<Ending>(['limit', 'lost'])('are named when the run ends early (%s)', async (ending) => {
    const core = createCore(
      [writeNote('Seeds.md'), { ...writeNote('Beds.md'), status: acp.ToolCallStatus.IN_PROGRESS }],
      ending,
    )

    const reply = await askOver(core.answers)

    expect(reply).toMatchObject({
      ok: true,
      value: { run: core.runs[0], changes: [{ path: 'Seeds.md' }, { path: 'Beds.md' }] },
    })
    expect(reply.ok && reply.value.text).toBeTruthy()
  })
})
