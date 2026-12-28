import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setPluginLocales, type WorkTask } from '@numen/plugin-host'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'
import { createNoticeQueue } from '@numen/workbench'
import { formatError } from '@/shared/api/errors'
import type { TaskApi } from '../api/tasks'
import { useWindowTasks } from './useWindowTasks'

const CONNECTION_LOST = 'lost touch with numen — the window keeps trying'

const INDEXING: WorkTask = {
  id: 'indexing',
  label: 'Indexing the vault',
  about: 'Garden',
  progress: { completedCount: 0, total: 0, counting: 'items' },
  error: '',
  source: { isUserStarted: false, pluginId: '', pluginName: '' },
  params: {},
  isCancellable: true,
  kind: 'work',
}

const createTaskApi = (streams: readonly (() => AsyncGenerator<readonly WorkTask[]>)[]) => {
  const signals: AbortSignal[] = []
  const cancelTask = vi.fn<TaskApi['cancelTask']>(async () => undefined)
  const watchTasks = (signal: AbortSignal): AsyncGenerator<readonly WorkTask[]> => {
    signals.push(signal)
    const stream = streams[signals.length - 1]
    if (!stream) throw new Error('the test serves no further stream')
    return stream()
  }
  return { api: { watchTasks, cancelTask }, cancelTask, signals }
}

const mountTasks = (api: TaskApi) => {
  const notices = createNoticeQueue()
  let host: ReturnType<typeof useWindowTasks> | undefined
  const wrapper = mount(
    defineComponent({
      setup: () => {
        host = useWindowTasks(api, notices)
        return () => null
      },
    }),
  )
  const listTasks = (): string[][] => {
    let listed: string[][] = []
    host?.watch((tasks) => (listed = tasks.map((one) => [one.label, one.state]))).dispose()
    return listed
  }
  return { wrapper, notices, listTasks, cancel: async (id: string) => host?.cancel(id) }
}

async function* loseStream(): AsyncGenerator<readonly WorkTask[]> {
  throw new Error('task stream lost')
}

async function* serveIndexing(): AsyncGenerator<readonly WorkTask[]> {
  yield [INDEXING]
  await new Promise<never>(() => undefined)
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  setLanguage('en')
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('useWindowTasks', () => {
  it('lists the tasks of the core', async () => {
    const { listTasks } = mountTasks(createTaskApi([serveIndexing]).api)
    expect(listTasks()).toStrictEqual([])

    await flushPromises()

    expect(listTasks()).toStrictEqual([['Indexing the vault', 'running']])
  })

  it('lists the task of a plugin in the language of the window', async () => {
    const pluginId = 'org.example.scans'
    setPluginLocales(
      [
        {
          id: pluginId,
          locales: { en: '{"task.read": "Reading {file}"}', ru: '{"task.read": "Чтение: {file}"}' },
        },
      ],
      { createTranslator, getLanguage },
    )
    const { listTasks } = mountTasks(
      createTaskApi([
        async function* () {
          yield [
            {
              ...INDEXING,
              label: 'task.read',
              params: { file: 'tide.pdf' },
              source: { isUserStarted: true, pluginId, pluginName: 'Scan reader' },
            },
          ]
          await new Promise<never>(() => undefined)
        },
      ]).api,
    )
    await flushPromises()
    expect(listTasks()).toStrictEqual([['Reading tide.pdf', 'running']])

    setLanguage('ru')

    expect(listTasks()).toStrictEqual([['Чтение: tide.pdf', 'running']])
  })

  it('reports a lost stream, watches again after a second and lists the notice as a failed task', async () => {
    const { api, signals } = createTaskApi([loseStream, serveIndexing])
    const { notices, listTasks } = mountTasks(api)
    await flushPromises()
    expect(signals).toHaveLength(1)
    expect(notices.notices.value).toMatchObject([{ text: CONNECTION_LOST, severity: 'error' }])

    await vi.advanceTimersByTimeAsync(1_000)

    expect(signals).toHaveLength(2)
    expect(listTasks()).toStrictEqual([
      ['Indexing the vault', 'running'],
      [CONNECTION_LOST, 'failed'],
    ])
  })

  it('reports why a task could not be cancelled and rejects', async () => {
    const { api, cancelTask } = createTaskApi([serveIndexing])
    const failure = new Error('cancel failed')
    cancelTask.mockRejectedValueOnce(failure)
    const { notices, cancel } = mountTasks(api)
    await flushPromises()

    await expect(cancel('indexing')).rejects.toThrow('cancel failed')

    expect(cancelTask).toHaveBeenCalledExactlyOnceWith('indexing')
    expect(notices.notices.value).toMatchObject([{ text: formatError(failure), severity: 'error' }])
  })

  it('aborts the stream and watches no more when the window unmounts', async () => {
    let end: () => void = () => undefined
    const { api, signals } = createTaskApi([
      async function* () {
        yield [INDEXING]
        await new Promise<void>((resolve) => (end = resolve))
      },
    ])
    const { wrapper, notices } = mountTasks(api)
    await flushPromises()
    expect(signals[0]?.aborted).toBe(false)

    wrapper.unmount()
    end()
    await vi.advanceTimersByTimeAsync(1_000)

    expect(signals.map((one) => one.aborted)).toStrictEqual([true])
    expect(notices.notices.value).toStrictEqual([])
  })
})
