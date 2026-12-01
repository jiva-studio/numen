import { describe, expect, it, vi } from 'vitest'
import type { LogEntry, LogHost, LogLevel } from '@numen/plugin-sdk'
import { createLogsView } from './logs'

function createEntry(index: number, level: LogLevel = 'info', source = 'rpc'): LogEntry {
  return {
    time: Date.UTC(2026, 10, 18, 12, 0, 0, index % 1000),
    level,
    source,
    message: `entry-${index}`,
    properties: {},
  }
}

function createStubLogHost() {
  let handler: ((entries: readonly LogEntry[]) => void) | undefined
  const dispose = vi.fn()
  const host: LogHost = {
    getLevel: () => Promise.resolve('info'),
    setLevel: () => Promise.resolve(),
    watch: (onBatch) => {
      handler = onBatch
      return { dispose }
    },
    write: () => Promise.resolve(),
  }
  return {
    host,
    dispose,
    emit: (entries: readonly LogEntry[]) => handler?.(entries),
  }
}

describe('createLogsView', () => {
  it('starts in loading phase and transitions to ready even on an empty batch', () => {
    const { host, emit } = createStubLogHost()
    const controller = createLogsView(host)

    expect(controller.view.phase.value).toBe('loading')
    controller.start()
    expect(controller.view.phase.value).toBe('loading')

    emit([])
    expect(controller.view.phase.value).toBe('ready')
    expect(controller.view.visibleRows.value).toStrictEqual([])
  })

  it('assigns ascending sequential ids and orders rows newest first', () => {
    const { host, emit } = createStubLogHost()
    const controller = createLogsView(host)
    controller.start()

    emit([createEntry(1), createEntry(2), createEntry(3)])
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([3, 2, 1])

    emit([createEntry(4)])
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([4, 3, 2, 1])

    const snapshot = controller.view.visibleRows.value
    emit([])
    expect(controller.view.visibleRows.value).toStrictEqual(snapshot)
  })

  it('caps retained rows at 1000 newest entries', () => {
    const { host, emit } = createStubLogHost()
    const controller = createLogsView(host)
    controller.start()

    const initial = Array.from({ length: 1_000 }, (_, i) => createEntry(i + 1))
    emit(initial)
    expect(controller.view.visibleRows.value).toHaveLength(1_000)
    expect(controller.view.visibleRows.value[0]?.id).toBe(1_000)
    expect(controller.view.visibleRows.value[999]?.id).toBe(1)

    const overflow = Array.from({ length: 5 }, (_, i) => createEntry(1_001 + i))
    emit(overflow)
    expect(controller.view.visibleRows.value).toHaveLength(1_000)
    expect(controller.view.visibleRows.value[0]?.id).toBe(1_005)
    expect(controller.view.visibleRows.value[999]?.id).toBe(6)
  })

  it('toggles levels, search query, and expanded row ids', () => {
    const { host, emit } = createStubLogHost()
    const controller = createLogsView(host)
    controller.start()

    emit([createEntry(1, 'debug', 'sql'), createEntry(2, 'error', 'rpc')])
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([2, 1])

    controller.view.toggleLevel('debug')
    expect(controller.view.levels.value.has('debug')).toBe(false)
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([2])

    controller.view.toggleLevel('debug')
    expect(controller.view.levels.value.has('debug')).toBe(true)
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([2, 1])

    controller.view.setSearchQuery('sql')
    expect(controller.view.searchQuery.value).toBe('sql')
    expect(controller.view.visibleRows.value.map((r) => r.id)).toStrictEqual([1])

    controller.view.toggleExpanded(1)
    expect(controller.view.expandedIds.value.has(1)).toBe(true)
    controller.view.toggleExpanded(1)
    expect(controller.view.expandedIds.value.has(1)).toBe(false)
  })

  it('transitions to unavailable when host is missing or watch throws', () => {
    const missing = createLogsView(undefined)
    missing.start()
    expect(missing.view.phase.value).toBe('unavailable')

    const failingHost: LogHost = {
      getLevel: () => Promise.resolve('info'),
      setLevel: () => Promise.resolve(),
      watch: () => {
        throw new Error('permission denied')
      },
      write: () => Promise.resolve(),
    }
    const failed = createLogsView(failingHost)
    failed.start()
    expect(failed.view.phase.value).toBe('unavailable')
  })

  it('disposes the subscription on stop and ignores stop before start or repeated stop', () => {
    const { host, dispose } = createStubLogHost()
    const controller = createLogsView(host)

    expect(() => controller.stop()).not.toThrow()
    expect(dispose).not.toHaveBeenCalled()

    controller.start()
    controller.stop()
    expect(dispose).toHaveBeenCalledTimes(1)

    controller.stop()
    expect(dispose).toHaveBeenCalledTimes(1)
  })
})
