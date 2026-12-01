import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import type { SlotHost, SlotItem } from '@numen/plugin-sdk'
import { useSlotEntries } from './useSlotEntries'

const SEPARATOR: SlotItem = { kind: 'separator', key: 'sep-1' }

describe('useSlotEntries', () => {
  it('reads synchronous initial entries from the host and disposes the watch on scope teardown', () => {
    const dispose = vi.fn()
    const host: SlotHost = {
      getEntries: () => [SEPARATOR],
      watchEntries: (_slot, handler) => {
        handler([SEPARATOR])
        return { dispose }
      },
    }
    const scope = effectScope()

    const entries = scope.run(() => useSlotEntries(host, 'statusBar.left'))

    expect(entries?.value).toStrictEqual([SEPARATOR])

    scope.stop()

    expect(dispose).toHaveBeenCalledTimes(1)
  })

  it('starts empty when delivery is deferred and updates when entries arrive', () => {
    let deliver: ((entries: readonly SlotItem[]) => void) | undefined
    const host: SlotHost = {
      getEntries: () => [],
      watchEntries: (_slot, handler) => {
        deliver = handler
        return { dispose: vi.fn() }
      },
    }
    const scope = effectScope()

    const entries = scope.run(() => useSlotEntries(host, 'statusBar.left'))

    expect(entries?.value).toStrictEqual([])

    deliver?.([SEPARATOR])
    expect(entries?.value).toStrictEqual([SEPARATOR])

    scope.stop()
  })
})
