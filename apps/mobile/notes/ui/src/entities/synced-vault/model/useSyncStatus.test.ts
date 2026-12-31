/**
 * How the Sync screen follows the status of Numen Sync: while it is shown and Numen is on the screen, and again a
 * second after the stream ended.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createSyncApi, useSyncStatus } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createStatusChange,
  createWireVault,
} from '@/shared/testing/syncWire'

function mountFollower(isActive = ref(true)) {
  const plugin = createPluginFetch()
  const api = createSyncApi(
    createPluginCaller('http://127.0.0.1:1', 't0ken', plugin.fetch),
    SYNC_SERVICE,
    () => PHONE_VAULT_ID,
  )
  let follower!: ReturnType<typeof useSyncStatus>
  const wrapper = mount(
    defineComponent({
      setup() {
        follower = useSyncStatus(api, () => isActive.value)
        return () => h('div')
      },
    }),
  )
  return {
    plugin,
    wrapper,
    isActive,
    getStatus: () => follower.status.value,
    isUnavailable: () => follower.isUnavailable.value,
  }
}

afterEach(() => {
  vi.useRealTimers()
})

describe('useSyncStatus', () => {
  it('reports an empty stream and clears the warning on the first status', async () => {
    const { plugin, wrapper, getStatus, isUnavailable } = mountFollower()
    const first = await waitForStream(plugin)
    vi.useFakeTimers()
    first.end()
    await vi.advanceTimersByTimeAsync(1000)
    expect(isUnavailable()).toBe(true)
    const second = plugin.streams[1]!
    second.send(createStatusChange({ hasIdentity: false, isSyncChosen: false, vaults: [] }))
    await vi.advanceTimersByTimeAsync(0)
    expect(isUnavailable()).toBe(false)
    expect(getStatus()).toMatchObject({ hasIdentity: false, isSyncChosen: false, vaults: [] })
    second.end()
    await vi.advanceTimersByTimeAsync(0)
    expect(isUnavailable()).toBe(false)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('cancels the pending retry when the app goes to the background', async () => {
    const { plugin, wrapper, isActive } = mountFollower()
    const first = await waitForStream(plugin)
    vi.useFakeTimers()
    first.end()
    await vi.advanceTimersByTimeAsync(500)
    expect(vi.getTimerCount()).toBe(1)
    isActive.value = false
    await vi.advanceTimersByTimeAsync(0)
    expect(vi.getTimerCount()).toBe(0)
    isActive.value = true
    await vi.advanceTimersByTimeAsync(1000)
    expect(plugin.streams).toHaveLength(2)
    wrapper.unmount()
  })

  it('holds the last status of the stream', async () => {
    const { plugin, wrapper, getStatus } = mountFollower()

    const stream = await waitForStream(plugin)
    stream.send(createStatusChange({ vaults: [createWireVault({ state: 'connected' })] }))
    await flushPromises()

    expect(getStatus()?.vault?.state).toBe('connected')
    wrapper.unmount()
  })

  it('follows the status again a second after the stream ended', async () => {
    const { plugin, wrapper } = mountFollower()
    const first = await waitForStream(plugin)
    vi.useFakeTimers()

    first.end()
    await vi.advanceTimersByTimeAsync(500)
    expect(plugin.streams).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(600)

    expect(plugin.streams).toHaveLength(2)
    wrapper.unmount()
  })

  it('stops following when the screen is closed', async () => {
    const { plugin, wrapper } = mountFollower()
    const stream = await waitForStream(plugin)
    vi.useFakeTimers()

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(0)

    expect(stream.signal?.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('closes the status stream while the app is in the background and reopens it on resume', async () => {
    const { plugin, wrapper, isActive } = mountFollower()
    const first = await waitForStream(plugin)

    isActive.value = false
    await flushPromises()
    expect(first.signal?.aborted).toBe(true)

    isActive.value = true
    await flushPromises()
    const second = await waitForStream(plugin, 2)
    expect(second.signal?.aborted).toBe(false)
    wrapper.unmount()
  })

  it('opens no stream while Numen is off the screen', async () => {
    const { plugin, wrapper } = mountFollower(ref(false))
    await flushPromises()

    expect(plugin.streams).toHaveLength(0)
    wrapper.unmount()
  })

  it('opens no stream again once the screen is closed while it follows the status', async () => {
    const { plugin, wrapper } = mountFollower()
    await waitForStream(plugin)
    vi.useFakeTimers()

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(2000)

    expect(plugin.streams).toHaveLength(1)
  })

  it('opens no stream again once the screen is closed while it waits to follow again', async () => {
    const { plugin, wrapper } = mountFollower()
    const first = await waitForStream(plugin)
    vi.useFakeTimers()

    first.end()
    await vi.advanceTimersByTimeAsync(500)
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(2000)

    expect(plugin.streams).toHaveLength(1)
  })
})
