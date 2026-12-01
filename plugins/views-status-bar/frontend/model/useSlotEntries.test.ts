import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import type { SlotHost } from '@numen/plugin-sdk'
import { useSlotEntries } from './useSlotEntries'

describe('useSlotEntries', () => {
  it('starts empty before the host delivers entries and disposes the watch on scope teardown', () => {
    const dispose = vi.fn()
    const host: SlotHost = {
      getEntries: () => [],
      watchEntries: () => ({ dispose }),
    }
    const scope = effectScope()

    const entries = scope.run(() => useSlotEntries(host, 'statusBar.left'))

    expect(entries?.value).toStrictEqual([])

    scope.stop()

    expect(dispose).toHaveBeenCalledTimes(1)
  })
})
