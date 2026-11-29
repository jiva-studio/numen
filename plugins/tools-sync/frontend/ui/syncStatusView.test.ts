import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { SyncState } from '../model/sync'
import { createSyncView } from './syncStatusView'

describe('createSyncView', () => {
  it('defines a SyncStatusView component', () => {
    const state: SyncState = {
      phase: ref('synced'),
      percent: ref(null),
      rows: ref([]),
      start: vi.fn(),
      stop: vi.fn(),
    }

    const View = createSyncView(state)

    expect(View.name).toBe('SyncStatusView')
  })
})
