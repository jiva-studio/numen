import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { effectScope, type EffectScope } from 'vue'
import { asFailure } from '@numen/result'
import { createPluginDataRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { createChatSettingsApi } from '../api/chatSettings'
import { useRetentionRefresh } from './useRetentionRefresh'

const scopes: EffectScope[] = []

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  setVisibility('visible')
})

function startRefresh() {
  const plugin = createPluginFetch({ RefreshRetention: {} })
  const api = createChatSettingsApi({
    plugins: createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
    service: 'test.chat-history.service',
    vaults: { getOpenVault: () => Promise.resolve(asFailure('no vault is open')) },
    data: createPluginDataRpc(createCoreTransport({})),
  })
  const scope = effectScope()
  scopes.push(scope)
  scope.run(() => useRetentionRefresh(() => api))
  return { plugin, scope }
}

describe('the check of expired chats', () => {
  it('runs on each return to the app', async () => {
    const { plugin } = startRefresh()
    setVisibility('hidden')
    expect(plugin.getRequests('RefreshRetention')).toHaveLength(0)

    setVisibility('visible')
    await flushPromises()
    setVisibility('hidden')
    setVisibility('visible')
    await flushPromises()
    expect(plugin.getRequests('RefreshRetention')).toHaveLength(2)
  })

  it('stops with its scope', () => {
    const { plugin, scope } = startRefresh()
    scope.stop()
    setVisibility('visible')
    expect(plugin.getRequests('RefreshRetention')).toHaveLength(0)
  })
})
