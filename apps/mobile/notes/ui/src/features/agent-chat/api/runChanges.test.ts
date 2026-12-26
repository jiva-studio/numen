import { describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { createAgentClients } from '@/shared/api/clients'
import { createRunApi, readRunReply } from './runChanges'

const STARTED_AT = 1_800_000_000_000

interface Entry {
  readonly changeSet: string
  readonly path: string
  readonly kind?: string
  readonly pathBefore?: string
  readonly age?: number
  readonly isReverted?: boolean
}

function createHistory(entries: readonly Entry[]) {
  const pages: bigint[] = []
  const changes = entries.map(({ kind = 'write', pathBefore = '', age = 0, ...entry }, at) => ({
    ...entry,
    kind,
    pathBefore,
    id: BigInt(entries.length - at),
    timeUnixMs: BigInt(STARTED_AT - age),
  }))
  const transport = createCoreTransport({
    history: {
      listChanges: ({ before, limit }) => {
        pages.push(before)
        const older = changes.filter(({ id }) => before === 0n || id < before)
        return { changes: older.slice(0, limit) }
      },
    },
  })
  return { pages, history: createAgentClients(transport).history }
}

const listEntries = (count: number, entry: Entry): Entry[] =>
  Array.from({ length: count }, () => entry)

const SEEDS = { changes: [{ path: 'Seeds.md' }], run: 'run-tidy' }

const RUN = { vaultId: 'garden', run: 'run-tidy', startedAt: STARTED_AT }

describe('the changes of a run', () => {
  it('reads no page past the entries older than the run', async () => {
    const { history, pages } = createHistory([
      { changeSet: 'run-tidy', path: 'Seeds.md' },
      ...listEntries(600, { changeSet: 'run-before', path: 'Beds.md', age: 1 }),
    ])
    expect(await readRunReply(history, RUN, true)).toEqual(SEEDS)
    expect(pages).toHaveLength(1)
  })

  it('finds the entries under those another run wrote at the same time', async () => {
    const { history } = createHistory([
      ...listEntries(300, { changeSet: 'run-other', path: 'Beds.md' }),
      { changeSet: 'run-tidy', path: 'Seeds.md' },
    ])
    expect(await readRunReply(history, RUN, true)).toEqual(SEEDS)
  })

  it('names a note moved to the path of a deleted one once, as changed', async () => {
    const { history } = createHistory([
      { changeSet: 'run-tidy', kind: 'move', path: 'Seeds.md', pathBefore: 'New seeds.md' },
      { changeSet: 'run-tidy', kind: 'remove', path: '.trash/Seeds.md', pathBefore: 'Seeds.md' },
    ])
    expect(await readRunReply(history, RUN, true)).toEqual(SEEDS)
  })
})

describe('the runs of a chat read again', () => {
  it('offers no undo of a run the history holds as undone', async () => {
    const { history } = createHistory([
      { changeSet: 'run-tidy', path: 'Seeds.md', isReverted: true },
    ])
    const api = createRunApi(history)

    const replies = await api.readRunReplies('garden', ['run-tidy'], STARTED_AT)

    expect(replies.get('run-tidy')).toEqual({
      ...SEEDS,
      undo: { isOffered: false, note: 'Undone' },
    })
  })
})
