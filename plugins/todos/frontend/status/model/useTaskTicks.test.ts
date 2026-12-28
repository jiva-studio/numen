import { describe, expect, it, vi } from 'vitest'
import type { ApiError, Result } from '@numen/plugin-sdk'
import { createTask } from '../../testing/fakeApi'
import type { SetTaskDoneResponse, TaskWriter } from '../../types'
import { t } from '../../lib/t'
import { useTaskTicks } from './useTaskTicks'

function createDeferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((res) => {
    resolve = res
  })
  return { promise, resolve }
}

const SAMPLE_TASK = createTask({ path: 'a.md', line: 1, text: 'Task' })

describe('useTaskTicks', () => {
  it('treats recurring tasks and invalidRecurrence issues as non-tickable', async () => {
    const setTaskDone = vi.fn<TaskWriter['setTaskDone']>()
    const ticks = useTaskTicks(
      { setTaskDone },
      () => '2026-05-01',
      vi.fn(async () => undefined),
      vi.fn(),
    )

    const recurring = createTask({ path: 'a.md', line: 1, text: 'Task', recurrence: '1w' })
    const invalidRec = createTask({
      path: 'a.md',
      line: 1,
      text: 'Task',
      issues: ['invalidRecurrence'],
    })
    const otherIssue = createTask({
      path: 'a.md',
      line: 1,
      text: 'Task',
      issues: ['invalidDue'],
    })

    expect(ticks.isRecurring(recurring)).toBe(true)
    expect(ticks.isRecurring(invalidRec)).toBe(true)
    expect(ticks.isRecurring(otherIssue)).toBe(false)
    expect(ticks.isTickable(invalidRec)).toBe(false)
    expect(ticks.isTickable(otherIssue)).toBe(true)

    await ticks.tick(recurring)
    await ticks.tick(invalidRec)
    expect(setTaskDone).not.toHaveBeenCalled()
  })

  it('reports transport failures and backend note errors, and stays silent on clean ticks', async () => {
    const showError = vi.fn()
    const reload = vi.fn(async () => undefined)
    const setTaskDone = vi
      .fn<TaskWriter['setTaskDone']>()
      .mockResolvedValueOnce({ ok: false, error: { code: 'internal', message: 'boom' } })
      .mockResolvedValueOnce({
        ok: true,
        value: { task: SAMPLE_TASK, change: '', error: 'stale' },
      })
      .mockResolvedValueOnce({
        ok: true,
        value: { task: SAMPLE_TASK, change: 'completed', error: '' },
      })

    const ticks = useTaskTicks({ setTaskDone }, () => '2026-05-01', reload, showError)

    await ticks.tick(SAMPLE_TASK)
    expect(showError).toHaveBeenLastCalledWith(t('error.tickFailed'))

    await ticks.tick(SAMPLE_TASK)
    expect(showError).toHaveBeenLastCalledWith(t('error.noteChanged'))

    showError.mockClear()
    await ticks.tick(SAMPLE_TASK)
    expect(showError).not.toHaveBeenCalled()
    expect(reload).toHaveBeenCalledTimes(3)
  })

  it('removes only the finished task from pending while another task is still ticking', async () => {
    const first = createDeferred<Result<SetTaskDoneResponse, ApiError>>()
    const second = createDeferred<Result<SetTaskDoneResponse, ApiError>>()
    const setTaskDone = vi
      .fn<TaskWriter['setTaskDone']>()
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise)
    const ticks = useTaskTicks(
      { setTaskDone },
      () => '2026-05-01',
      async () => undefined,
      vi.fn(),
    )

    const t1 = createTask({ path: 'a.md', line: 1, text: 'First' })
    const t2 = createTask({ path: 'a.md', line: 2, text: 'Second' })

    const p1 = ticks.tick(t1)
    const p2 = ticks.tick(t2)
    expect(ticks.isTickable(t1)).toBe(false)
    expect(ticks.isTickable(t2)).toBe(false)

    first.resolve({ ok: true, value: { task: t1, change: 'completed', error: '' } })
    await p1
    expect(ticks.isTickable(t1)).toBe(true)
    expect(ticks.isTickable(t2)).toBe(false)

    second.resolve({ ok: true, value: { task: t2, change: 'completed', error: '' } })
    await p2
    expect(ticks.isTickable(t2)).toBe(true)
  })
})
