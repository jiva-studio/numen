import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick, shallowRef } from 'vue'
import { setLanguage } from '@numen/ui'
import { setPluginLocales } from './manifestTexts'
import { createPluginTasks } from './pluginTasks'

type WindowTask = Parameters<typeof createPluginTasks>[0]['value'][number]

const createTask = (id: string, pluginId: string): WindowTask => ({
  id,
  label: 'Working',
  about: `notes/${id}.md`,
  progress: { completedCount: 1, total: 2 },
  error: '',
  params: {},
  source: { pluginId, pluginName: pluginId ? 'Example' : '' },
})

afterEach(() => {
  setLanguage('en')
  setPluginLocales([])
})

describe('createPluginTasks', () => {
  it('reports the title and the failure of a task again when the language changes', async () => {
    const pluginId = 'md.example.mine'
    setPluginLocales([
      {
        id: pluginId,
        locales: {
          en: '{"task.read": "Reading {file}", "task.locked": "{file} is locked"}',
          ru: '{"task.read": "Чтение: {file}", "task.locked": "Файл {file} закрыт"}',
        },
      },
    ])
    const task = { ...createTask('a', pluginId), label: 'task.read', error: 'task.locked' }
    const tasks = shallowRef<readonly WindowTask[]>([{ ...task, params: { file: 'tide.pdf' } }])
    const handler = vi.fn()
    createPluginTasks(tasks, pluginId).watch(handler)
    expect(handler.mock.lastCall?.[0]).toMatchObject([
      { title: 'Reading tide.pdf', error: 'tide.pdf is locked' },
    ])

    setLanguage('ru')
    await nextTick()

    expect(handler.mock.lastCall?.[0]).toMatchObject([
      { title: 'Чтение: tide.pdf', error: 'Файл tide.pdf закрыт' },
    ])
  })

  it('watch reports only the tasks of the calling plugin', () => {
    const tasks = shallowRef<readonly WindowTask[]>([
      createTask('a', 'md.example.mine'),
      createTask('b', 'md.example.other'),
      createTask('c', ''),
    ])
    const handler = vi.fn()

    createPluginTasks(tasks, 'md.example.mine').watch(handler)

    expect(handler).toHaveBeenCalledWith([
      {
        id: 'a',
        pluginId: 'md.example.mine',
        pluginName: 'Example',
        title: 'Working',
        about: 'notes/a.md',
        done: 1,
        total: 2,
        error: '',
      },
    ])
  })

  it('watchAll reports the tasks of every plugin and not the core tasks', () => {
    const tasks = shallowRef<readonly WindowTask[]>([
      createTask('a', 'md.example.mine'),
      createTask('b', 'md.example.other'),
      createTask('c', ''),
    ])
    const handler = vi.fn()

    createPluginTasks(tasks, 'md.example.mine').watchAll(handler)

    expect(handler.mock.lastCall?.[0].map((one: { id: string }) => one.id)).toEqual(['a', 'b'])
  })

  it('reports each change until disposed', async () => {
    const tasks = shallowRef<readonly WindowTask[]>([])
    const handler = vi.fn()
    const watching = createPluginTasks(tasks, 'md.example.mine').watch(handler)

    tasks.value = [createTask('a', 'md.example.mine')]
    await nextTick()
    expect(handler).toHaveBeenCalledTimes(2)

    watching.dispose()
    tasks.value = []
    await nextTick()
    expect(handler).toHaveBeenCalledTimes(2)
  })
})
