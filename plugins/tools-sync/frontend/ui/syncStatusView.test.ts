import { describe, expect, it, vi } from 'vitest'
import { createSyncState } from '../model/sync'
import { createSyncView } from './syncStatusView'

describe('createSyncView', () => {
  it('defines a SyncStatusView component', () => {
    const state = createSyncState({
      getStatus: vi.fn(),
      listVaults: vi.fn(),
    })

    const View = createSyncView(state, vi.fn())

    expect(View.name).toBe('SyncStatusView')
  })
})
