import { describe, expect, it, vi } from 'vitest'
import type { ApiError, Result } from '@numen/plugin-sdk'
import { createTask } from '../../testing/fakeApi'
import type { Filter, ListTasksResponse, TaskReader } from '../../types'
import { getNoteTitle, useTaskGroups } from './useTaskGroups'

function createDeferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((res) => {
    resolve = res
  })
  return { promise, resolve }
}

const SAMPLE_TASK = createTask({ path: 'notes/Plan.md', line: 1, text: 'Ship' })

describe('getNoteTitle', () => {
  it('returns the basename without its extension and keeps dotfiles or extensionless names', () => {
    expect(getNoteTitle('notes/sub/Plan.md')).toBe('Plan')
    expect(getNoteTitle('Plan.md')).toBe('Plan')
    expect(getNoteTitle('notes/a.b.md')).toBe('a.b')
    expect(getNoteTitle('notes/README')).toBe('README')
    expect(getNoteTitle('notes/.hidden')).toBe('.hidden')
    expect(getNoteTitle('.hidden')).toBe('.hidden')
  })
})

describe('useTaskGroups', () => {
  it('starts empty, passes clean filters for shown groups, and drops empty or failed groups', async () => {
    const filters: Filter[] = []
    const listTasks = vi.fn<TaskReader['listTasks']>(async (_today, filter) => {
      filters.push(filter)
      if (filter.due === 'overdue') {
        return { ok: true, value: { tasks: [SAMPLE_TASK], total: 1, revision: 1 } }
      }
      if (filter.due === 'today') {
        return { ok: true, value: { tasks: [], total: 0, revision: 1 } }
      }
      return { ok: false, error: { code: 'internal', message: 'fail' } }
    })
    const { groups, load } = useTaskGroups(
      { listTasks },
      () => '2026-05-01',
      () => ({ overdue: true, today: true, nextSevenDays: true, noDate: false }),
    )

    expect(groups.value).toStrictEqual([])

    await load()

    expect(filters[0]).toStrictEqual({
      status: ['open'],
      due: 'overdue',
      from: '',
      to: '',
      projects: [],
      contexts: [],
      priorities: [],
      path: '',
      text: '',
    })
    expect(groups.value).toHaveLength(1)
    expect(groups.value[0]?.key).toBe('overdue')
    expect(groups.value[0]?.total).toBe(1)
  })

  it('keeps only the result of the latest load when an earlier load settles later', async () => {
    const first = createDeferred<Result<ListTasksResponse, ApiError>>()
    const second = createDeferred<Result<ListTasksResponse, ApiError>>()
    const api: TaskReader = {
      listTasks: vi
        .fn<TaskReader['listTasks']>()
        .mockReturnValueOnce(first.promise)
        .mockReturnValueOnce(second.promise),
    }
    const { groups, load } = useTaskGroups(
      api,
      () => '2026-05-01',
      () => ({ overdue: true, today: false, nextSevenDays: false, noDate: false }),
    )

    const load1 = load()
    const load2 = load()

    second.resolve({ ok: true, value: { tasks: [SAMPLE_TASK], total: 2, revision: 2 } })
    await load2
    expect(groups.value[0]?.total).toBe(2)

    first.resolve({ ok: true, value: { tasks: [], total: 9, revision: 1 } })
    await load1
    expect(groups.value[0]?.total).toBe(2)
  })
})
