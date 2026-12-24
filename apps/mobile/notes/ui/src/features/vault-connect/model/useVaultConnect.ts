import { ref } from 'vue'
import {
  getConnectProblem,
  type ConnectRequest,
  type RemoteVault,
  type SyncApi,
} from '@/entities/synced-vault'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import { useConnectQuestion } from './useConnectQuestion'

/**
 * Connects the vault of the phone, whose id `vaultId` gives, to a synced vault of the account, or makes a new synced
 * vault of it. When notes of the phone have another text in the synced vault, `confirmation` asks first, and the vault
 * is connected only on its `confirm`. One connection runs at a time, and none while the vault of the phone is not
 * known. `remote` is the synced vaults of the account, which `load` lists; a list that fails leaves the last one.
 */
export function useVaultConnect(
  api: SyncApi,
  vaultId: () => string | undefined,
  remote: KnownValue<readonly RemoteVault[]> = createKnownValue<readonly RemoteVault[]>([]),
) {
  const problem = ref('')
  const isBusy = ref(false)
  const confirmation = useConnectQuestion(async (request) => {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      await connect(request)
    } finally {
      isBusy.value = false
    }
  })

  async function load(): Promise<void> {
    const listed = await remote.update(() => api.listRemoteVaults())
    problem.value = listed.ok ? '' : listed.error
  }

  async function runConnection(step: (id: string) => Promise<void>): Promise<void> {
    const id = vaultId()
    if (isBusy.value || id === undefined) return
    isBusy.value = true
    problem.value = ''
    try {
      await step(id)
    } finally {
      isBusy.value = false
    }
  }

  async function connect(request: ConnectRequest): Promise<void> {
    const connected = await api.connectVault(request)
    if (!connected.ok) problem.value = getConnectProblem(connected.error)
  }

  function connectExisting(remoteId: string): Promise<void> {
    return runConnection(async (id) => {
      const differ = await api.getConnectPreview(id, remoteId)
      if (!differ.ok) {
        problem.value = differ.error
        return
      }
      const request: ConnectRequest = { vaultId: id, mode: 'existing', remoteId }
      if (differ.value > 0) {
        confirmation.ask(request, differ.value)
        return
      }
      confirmation.cancel()
      await connect(request)
    })
  }

  function connectNew(): Promise<void> {
    return runConnection((id) => {
      confirmation.cancel()
      return connect({ vaultId: id, mode: 'new' })
    })
  }

  return {
    remote: remote.current,
    problem,
    isBusy,
    load,
    connectExisting,
    connectNew,
    confirmation,
  }
}
