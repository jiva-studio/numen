import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { createSyncState } from '../model/sync'
import { createSyncView } from './syncStatusView'

describe('createSyncView', () => {
  it('defines a SyncStatusView component', () => {
    const state = createSyncState({ change: shallowRef(undefined) })

    const View = createSyncView(state, () => undefined)

    expect(View.name).toBe('SyncStatusView')
  })
})
