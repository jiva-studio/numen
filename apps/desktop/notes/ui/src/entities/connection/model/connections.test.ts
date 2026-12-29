import { afterEach, describe, expect, it, vi } from 'vitest'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type { Result } from '@numen/result'
import type {
  ConnectionChange,
  ConnectionDraft,
  ConnectionFailure,
  ConnectionInfo,
  ConnectionTypeInfo,
} from '../lib/types'

/** What the core lists of the types. */
interface TypeList {
  readonly types: readonly ConnectionTypeInfo[]
  readonly operations: readonly { readonly name: string; readonly title: string }[]
}
import { createConnectionApi } from '../api/connections'
import { createConnectionStore } from './connections'

afterEach(() => setPluginLocales([], createTranslator))

const asValue = <T>(value: T): Result<T, ConnectionFailure> => ({ ok: true, value })
const asFailure = (error: ConnectionFailure): Result<never, ConnectionFailure> => ({
  ok: false,
  error,
})

/** The calls of the connection client, which a test answers. */
interface ConnectionClient {
  listTypes(): Promise<TypeList>
  list(): Promise<readonly ConnectionInfo[]>
  create(draft: ConnectionDraft): Promise<Result<ConnectionInfo, ConnectionFailure>>
  update(change: ConnectionChange): Promise<Result<ConnectionInfo, ConnectionFailure>>
  delete(id: string): Promise<Result<undefined, ConnectionFailure>>
}

const connection = (overrides: Partial<ConnectionInfo> = {}): ConnectionInfo => ({
  id: 'c00000001',
  typeId: 'a.b/x',
  name: 'Work',
  revision: 1,
  fields: {},
  secretKeysSet: [],
  isTypeAvailable: true,
  isComplete: true,
  isDetected: false,
  path: '',
  uses: [],
  ...overrides,
})

const typeInfo = (overrides: Partial<ConnectionTypeInfo> = {}): ConnectionTypeInfo => ({
  id: 'a.b/x',
  pluginId: 'a.b',
  pluginName: 'A',
  title: 'X',
  description: '',
  operations: ['llm.complete'],
  fields: [],
  rowFields: [],
  isAvailable: true,
  ...overrides,
})

const createClient = (overrides: Partial<ConnectionClient> = {}): ConnectionClient => ({
  listTypes: () => Promise.resolve({ types: [typeInfo()], operations: [] }),
  list: () => Promise.resolve([connection()]),
  create: () => Promise.resolve(asValue(connection({ id: 'c00000002' }))),
  update: () => Promise.resolve(asValue(connection({ revision: 2 }))),
  delete: () => Promise.resolve(asValue(undefined)),
  ...overrides,
})

const createStore = (client: ConnectionClient) => {
  const notify = vi.fn()
  const api = createConnectionApi({
    ...client,
    listRowOptions: () => Promise.resolve(asValue({ options: [], isPartial: false })),
  })
  return { api, notify, store: createConnectionStore(api, notify) }
}

describe('createConnectionStore', () => {
  it('starts empty, then loads the types and the connections and clears the notice', async () => {
    const { notify, store } = createStore(createClient())
    expect(store.connections.value).toStrictEqual([])
    expect(store.types.value).toStrictEqual([])

    await store.load()

    expect(store.connections.value.map((one) => one.name)).toStrictEqual(['Work'])
    expect(store.types.value).toStrictEqual([typeInfo()])
    expect(notify).toHaveBeenCalledWith('')
  })

  it('lists row options through the client', async () => {
    const listRowOptions = vi.fn((_request: object) =>
      Promise.resolve(
        asValue({ options: [{ value: 'gpt-4o', title: 'GPT-4o', group: '' }], isPartial: false }),
      ),
    )
    const api = createConnectionApi({ ...createClient(), listRowOptions })

    const answer = await api.listRowOptions('c00000001', 'model', { tier: 'pro' }, ['llm.complete'])

    expect(listRowOptions).toHaveBeenCalledWith({
      connectionId: 'c00000001',
      field: 'model',
      options: { tier: 'pro' },
      operations: ['llm.complete'],
    })
    expect(answer).toStrictEqual({
      ok: true,
      value: { options: [{ value: 'gpt-4o', title: 'GPT-4o', group: '' }], isPartial: false },
    })
  })

  it('keeps the first title of each operation and leaves out an empty one', async () => {
    const { store } = createStore(
      createClient({
        listTypes: () =>
          Promise.resolve({
            types: [],
            operations: [
              { name: 'acp.task', title: 'run agent tasks' },
              { name: 'acp.task', title: 'do tasks' },
              { name: 'llm.chat', title: '' },
            ],
          }),
      }),
    )

    await store.load()

    expect(store.operationTitles.value).toStrictEqual({ 'acp.task': 'run agent tasks' })
  })

  it('reports a failed read and keeps the connections', async () => {
    let isFailing = false
    const { notify, store } = createStore(
      createClient({
        list: () =>
          isFailing
            ? Promise.reject(new Error('core unreachable'))
            : Promise.resolve([connection()]),
      }),
    )
    await store.load()
    isFailing = true

    await store.load()

    expect(store.connections.value).toHaveLength(1)
    expect(notify).toHaveBeenLastCalledWith(
      expect.stringContaining('The connections could not be read.'),
      'error',
    )
  })

  it('reads the list again after a create, and answers with the connection', async () => {
    const list = vi.fn(() =>
      Promise.resolve([connection(), connection({ id: 'c00000002', name: 'New' })]),
    )
    const { store } = createStore(createClient({ list }))

    const answer = await store.create({
      typeId: 'a.b/x',
      name: 'New',
      fields: {},
      secrets: {},
    })

    expect(answer).toStrictEqual({ ok: true, value: expect.objectContaining({ id: 'c00000002' }) })
    expect(store.connections.value).toHaveLength(2)
  })

  it('names a connection left without a name after its type, with a number where the name is used', async () => {
    const create = vi.fn(() => Promise.resolve(asValue(connection({ id: 'c00000002' }))))
    const { store } = createStore(
      createClient({
        create,
        listTypes: () => Promise.resolve({ types: [typeInfo({ title: 'Agent' })], operations: [] }),
        list: () => Promise.resolve([connection({ name: 'agent' })]),
      }),
    )
    await store.load()

    await store.create({ typeId: 'a.b/x', name: ' ', fields: {}, secrets: {} })

    expect(create).toHaveBeenCalledWith({
      typeId: 'a.b/x',
      name: 'Agent 2',
      fields: {},
      secrets: {},
    })
  })

  it('answers a refused create with the words of the failure and writes no message', async () => {
    const { notify, store } = createStore(
      createClient({
        create: () => Promise.resolve(asFailure({ error: 'nameTaken', message: 'Work' })),
      }),
    )

    const answer = await store.create({
      typeId: 'a.b/x',
      name: 'Work',
      fields: {},
      secrets: {},
    })

    expect(answer).toStrictEqual({ ok: false, error: 'Another connection has this name.' })
    expect(notify).not.toHaveBeenCalled()
  })

  it.each([
    ['connection.addressScheme', 'The address must start with http:// or https://'],
    ['the type has no field "region"', 'A value is not accepted.'],
  ])('answers a refused field with the reason %s as %s', async (detail, error) => {
    const en = JSON.stringify({
      'connection.addressScheme': 'The address must start with http:// or https://',
    })
    setPluginLocales([{ id: '', locales: { en } }], createTranslator)
    const { store } = createStore(
      createClient({
        create: () =>
          Promise.resolve(
            asFailure({ error: 'invalidField', message: 'invalid request argument', detail }),
          ),
      }),
    )

    const answer = await store.create({ typeId: 'a.b/x', name: '', fields: {}, secrets: {} })

    expect(answer).toStrictEqual({ ok: false, error })
  })

  it('names a refused field by its title in the form, with the limit', async () => {
    const en = JSON.stringify({ 'connection.numberTooLarge': '{field}: at most {max}' })
    const garden = JSON.stringify({ 'beds.count': 'Number of beds' })
    setPluginLocales(
      [
        { id: '', locales: { en } },
        { id: 'a.b', locales: { en: garden } },
      ],
      createTranslator,
    )
    const field = {
      key: 'count',
      type: 'number',
      title: 'beds.count',
      description: '',
      isRequired: false,
      isAddress: false,
      options: [],
    } as const
    const refuse = () =>
      Promise.resolve(
        asFailure({
          error: 'invalidField',
          message: 'invalid request argument',
          detail: 'connection.numberTooLarge',
          params: { field: 'count', max: '32' },
        }),
      )
    const { store } = createStore(
      createClient({
        listTypes: () =>
          Promise.resolve({ types: [typeInfo({ fields: [field] })], operations: [] }),
        create: refuse,
        update: refuse,
      }),
    )
    await store.load()
    const draft = { name: 'Work', fields: { count: 64 }, secrets: {} }

    const created = await store.create({ ...draft, typeId: 'a.b/x' })
    const updated = await store.update({ ...draft, id: 'c00000001', revision: 1 })

    const refusal = { ok: false, error: 'Number of beds: at most 32' }
    expect(created).toStrictEqual(refusal)
    expect(updated).toStrictEqual(refusal)
  })

  it('answers a call that could not reach the core with the reason', async () => {
    const { store } = createStore(
      createClient({ update: () => Promise.reject(new Error('core unreachable')) }),
    )

    const answer = await store.update({
      id: 'c00000001',
      revision: 1,
      name: 'N',
      fields: {},
      secrets: {},
    })

    expect(answer).toStrictEqual({
      ok: false,
      error: formatError(new Error('core unreachable')),
    })
  })

  it('deletes a connection and reads the list again', async () => {
    const list = vi.fn(() => Promise.resolve([]))
    const remove = vi.fn(() => Promise.resolve(asValue(undefined)))
    const { store } = createStore(createClient({ list, delete: remove }))

    const answer = await store.delete('c00000001')

    expect(remove).toHaveBeenCalledWith('c00000001')
    expect(answer.ok).toBe(true)
    expect(store.connections.value).toHaveLength(0)
  })

  it('keeps the answer to the later read when an earlier read answers or rejects last', async () => {
    const answers: {
      resolve: (rows: readonly ConnectionInfo[]) => void
      reject: (reason: Error) => void
    }[] = []
    const list = () =>
      new Promise<readonly ConnectionInfo[]>((resolve, reject) => {
        answers.push({ resolve, reject })
      })
    const { notify, store } = createStore(createClient({ list }))

    const first = store.load()
    const second = store.load()
    const third = store.load()
    answers[2]?.resolve([connection({ name: 'Home' })])
    await third
    answers[0]?.resolve([connection({ name: 'Work' })])
    await first
    notify.mockClear()
    answers[1]?.reject(new Error('stale failure'))
    await second

    expect(store.connections.value.map((one) => one.name)).toStrictEqual(['Home'])
    expect(notify).not.toHaveBeenCalled()
  })

  it('reads the list again after an update the core refuses as stale', async () => {
    const list = vi.fn(() => Promise.resolve([connection({ revision: 3 })]))
    const update = () => Promise.resolve(asFailure({ error: 'staleRevision', message: '' }))
    const { store } = createStore(createClient({ list, update }))
    await store.load()

    const answer = await store.update({
      id: 'c00000001',
      revision: 1,
      name: 'Work',
      fields: {},
      secrets: {},
    })

    expect(answer).toStrictEqual({
      ok: false,
      error: 'Another window changed this connection. Save again to replace its changes.',
    })
    expect(list).toHaveBeenCalledTimes(2)
    expect(store.connections.value.map((one) => one.revision)).toStrictEqual([3])
  })

  it('reloads only after the first load', async () => {
    const list = vi.fn(() => Promise.resolve([connection()]))
    const { store } = createStore(createClient({ list }))

    await store.reload()
    expect(list).not.toHaveBeenCalled()

    await store.load()
    await store.reload()
    expect(list).toHaveBeenCalledTimes(2)
  })
})
