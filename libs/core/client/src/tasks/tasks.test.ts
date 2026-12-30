/** The work the core reports to a window, in the windows' terms, and a cancel asked of it. */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { WatchTasksResponseSchema } from '@numen/protocol'
import { TASK_KIND, TASK_UNIT, createWindowRpc } from '../clients'
import { createCoreTransport, createLostConnection } from '../testing'
import { createTaskClient, createTaskWatchClient, type TaskRpc } from './tasks'

const request = { watchTasks: vi.fn(), cancelTask: vi.fn() }

const tasks = createTaskClient(
  createWindowRpc(createCoreTransport({ windowService: request })),
  'desktop.example',
)

beforeEach(() => {
  vi.resetAllMocks()
})

const readAll = async <T>(stream: AsyncIterable<T>): Promise<T[]> => {
  const read: T[] = []
  for await (const one of stream) read.push(one)
  return read
}

describe('the work under way', () => {
  it('is counted in what each task counts, for the window named', async () => {
    request.watchTasks.mockImplementation(async function* () {
      yield {
        tasks: [
          {
            id: 'scan',
            title: 'Recognizing a scan',
            detail: 'library/scan.pdf',
            completedCount: 3n,
            totalCount: 10n,
            unit: TASK_UNIT.BYTES,
            failureReason: '',
            isUserStarted: true,
            pluginId: 'org.example.scans',
            pluginName: 'Scan reader',
            isCancellable: true,
            kind: TASK_KIND.NOTICE,
            params: { file: 'scan.pdf' },
          },
          {
            id: 'later',
            title: 'Later',
            unit: 99,
            failureReason: 'stopped',
            kind: TASK_KIND.UNSPECIFIED,
          },
        ],
      }
    })

    expect(await readAll(tasks.watchTasks(new AbortController().signal))).toStrictEqual([
      [
        {
          id: 'scan',
          label: 'Recognizing a scan',
          about: 'library/scan.pdf',
          progress: { completedCount: 3, total: 10, counting: 'bytes' },
          error: '',
          source: { isUserStarted: true, pluginId: 'org.example.scans', pluginName: 'Scan reader' },
          params: { file: 'scan.pdf' },
          isCancellable: true,
          kind: 'notice',
        },
        {
          id: 'later',
          label: 'Later',
          about: '',
          progress: { completedCount: 0, total: 0, counting: 'items' },
          error: 'stopped',
          source: { isUserStarted: false, pluginId: '', pluginName: '' },
          params: {},
          isCancellable: false,
          kind: 'work',
        },
      ],
    ])
    expect(request.watchTasks.mock.lastCall?.[0]).toMatchObject({ windowId: 'desktop.example' })
  })

  it('forwards the abort signal to watchTasks', async () => {
    const watchTasks = vi.fn(async function* () {
      yield create(WatchTasksResponseSchema, {})
    })
    const rpc: TaskRpc = { watchTasks, cancelTask: vi.fn() }
    const signal = new AbortController().signal

    await readAll(createTaskClient(rpc, 'desktop.example').watchTasks(signal))

    expect(watchTasks).toHaveBeenCalledWith({ windowId: 'desktop.example' }, { signal })
  })
})

describe('a cancel', () => {
  it('asks the core of the window to stop a task by its id', async () => {
    request.cancelTask.mockResolvedValue({})

    await tasks.cancelTask('making the vectors')

    expect(request.cancelTask.mock.lastCall?.[0]).toMatchObject({
      windowId: 'desktop.example',
      id: 'making the vectors',
    })
  })

  it('rejects when the core does not cancel the task', async () => {
    request.cancelTask.mockRejectedValue(createLostConnection('not found'))

    await expect(tasks.cancelTask('gone')).rejects.toThrow('not found')
  })
})

describe('the tasks of a text', () => {
  const textSubject = { vaultId: 'library', path: 'Talks/Spring tide.mp3', kind: 'transcript' }
  const client = createTaskWatchClient(
    createWindowRpc(createCoreTransport({ windowService: request })),
    'editor',
    textSubject,
  )

  it('reads the empty list once the core confirms the requested text', async () => {
    request.watchTasks.mockImplementation(async function* () {
      yield { textSubject, tasks: [] }
    })

    expect(await readAll(client.watchTasks(new AbortController().signal))).toStrictEqual([[]])
    expect(request.watchTasks.mock.lastCall?.[0]).toMatchObject({ windowId: 'editor', textSubject })
  })

  it.each([
    undefined,
    { ...textSubject, vaultId: 'other' },
    { ...textSubject, path: 'Talks/Other.mp3' },
    { ...textSubject, kind: 'recognition' },
  ])('rejects a later snapshot with a different or missing subject %s', async (subject) => {
    request.watchTasks.mockImplementation(async function* () {
      yield { textSubject, tasks: [] }
      yield { textSubject: subject, tasks: [] }
    })
    const updates = client.watchTasks(new AbortController().signal)

    expect((await updates.next()).value).toStrictEqual([])
    await expect(updates.next()).rejects.toThrow('The core did not confirm the requested text')
  })
})
