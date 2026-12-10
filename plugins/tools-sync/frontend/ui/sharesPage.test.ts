import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ReportedError } from '@numen/plugin-sdk'
import { SharesView, type ReceivedSharesClient } from '../shares'
import type { FolderSharesClient } from '../shares/api/shares'
import { createSharesPage } from './sharesPage'

const NEVER_MS = 2 ** 30

function createGivenClient(
  listShares = vi.fn<FolderSharesClient['listShares']>(() => Promise.resolve([])),
): FolderSharesClient {
  return {
    listShares,
    removeReader: vi.fn(() => Promise.resolve()),
    stopShare: vi.fn(() => Promise.resolve()),
  }
}

function createReceivedClient(
  listReceived = vi.fn<ReceivedSharesClient['listReceived']>(() => Promise.resolve([])),
): ReceivedSharesClient {
  return {
    listReceived,
    leaveShare: vi.fn(() => Promise.resolve()),
  }
}

describe('createSharesPage', () => {
  it('defines a SharesPage component with inheritAttrs disabled that loads shares on mount', async () => {
    const given = createGivenClient()
    const received = createReceivedClient()
    const Page = createSharesPage({ given, received, refreshMs: NEVER_MS })

    expect(Page.name).toBe('SharesPage')
    expect(Page.inheritAttrs).toBe(false)

    const wrapper = mount(Page)
    const view = wrapper.findComponent(SharesView)
    expect(view.exists()).toBe(true)
    expect(view.props('view')).toBeDefined()
    await vi.waitFor(() => expect(given.listShares).toHaveBeenCalledTimes(1))
    expect(received.listReceived).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('handles load rejection on mount via view.fail', async () => {
    const given = createGivenClient(
      vi.fn(() => Promise.reject(new ReportedError('cannot load shares'))),
    )
    const received = createReceivedClient()
    const Page = createSharesPage({ given, received, refreshMs: NEVER_MS })

    const wrapper = mount(Page)
    await vi.waitFor(() => expect(wrapper.text()).toContain('cannot load shares'))
    wrapper.unmount()
  })
})
