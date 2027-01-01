import { watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { SettingsStore } from '@/entities/settings'
import { useCloudVaults, watchCloudVaults, type RemoteVaults } from '@/entities/vault'
import { createStreamReader } from '@/shared/api/stream'

function getServer(settings: SettingsStore) {
  const provider = settings.state.plugins.value.find(
    (one) => one.capabilities.includes('vault.provider') && settings.read.isPluginEnabled(one.id),
  )
  if (!provider) return undefined
  return JSON.stringify([
    provider.id,
    settings.read.getCommittedSetting([provider.id, 'server']),
    settings.read.getCommittedSetting([provider.id, 'signInServer']),
  ])
}

export function createCloudListing(
  remote: RemoteVaults,
  identity: IdentityApi,
  settings: SettingsStore,
) {
  const readServer = () => getServer(settings)
  const cloud = useCloudVaults(remote, async () => {
    const server = readServer()
    if (server === undefined) return undefined
    const account = await identity.account.getIdentity().catch(() => undefined)
    if (!account || account.isRevoked) return undefined
    return JSON.stringify([server, account.accountFingerprint, account.deviceFingerprint])
  })
  const refresh = () => runInBackground(cloud.refresh(), reportFailure)
  const invalidate = () => {
    cloud.invalidate()
    refresh()
  }
  const stopSettings = watch(readServer, invalidate, { flush: 'sync' })
  const stopCloud = watchCloudVaults(refresh)
  const listening = new AbortController()
  const follow = createStreamReader({
    isOpen: () => !listening.signal.aborted,
    setLost: () => undefined,
    reset: cloud.invalidate,
  })
  runInBackground(
    follow(() => identity.changes.watchIdentity(listening.signal), invalidate),
    reportFailure,
  )
  refresh()
  return {
    cloud,
    close: () => {
      listening.abort()
      stopSettings()
      stopCloud()
    },
  }
}
