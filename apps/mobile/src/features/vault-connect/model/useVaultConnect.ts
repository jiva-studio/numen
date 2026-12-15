import { ref, shallowRef } from 'vue'
import type { ConnectRequest, RemoteVault, SyncApi } from '@/entities/synced-vault'
import { WORDS } from '../words'

/**
 * Connects the vault of the phone, whose id `vaultId` gives, to a synced vault of the account, or makes a new synced
 * vault of it. When notes of the phone have another text in the synced vault, `question` asks first, and the vault is
 * connected only on `confirm`. One connection runs at a time, and none while the vault of the phone is not known.
 * `remote` is the synced vaults of the account, which `load` lists.
 */
export function useVaultConnect(api: SyncApi, vaultId: () => string | undefined) {
  const remote = shallowRef<readonly RemoteVault[]>([])
  const question = ref('')
  const problem = ref('')
  const isBusy = ref(false)
  let asked: ConnectRequest | undefined

  async function load(): Promise<void> {
    const listed = await api.listRemoteVaults()
    remote.value = listed.ok ? listed.value : []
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
    asked = undefined
    question.value = ''
    const connected = await api.connectVault(request)
    if (!connected.ok) problem.value = connected.error
  }

  function connectExisting(remoteId: string): Promise<void> {
    return runConnection(async (id) => {
      const differ = await api.getConnectPreview(id, remoteId)
      if (!differ.ok) {
        problem.value = differ.error
        return
      }
      const request: ConnectRequest = { vaultId: id, mode: 'existing', remoteId }
      if (differ.value === 0) {
        await connect(request)
        return
      }
      asked = request
      question.value = WORDS.notesDiffer(differ.value)
    })
  }

  function connectNew(): Promise<void> {
    return runConnection((id) => connect({ vaultId: id, mode: 'new' }))
  }

  async function confirm(): Promise<void> {
    const request = asked
    if (request === undefined || isBusy.value) return
    isBusy.value = true
    try {
      await connect(request)
    } finally {
      isBusy.value = false
    }
  }

  function cancel(): void {
    asked = undefined
    question.value = ''
  }

  return { remote, question, problem, isBusy, load, connectExisting, connectNew, confirm, cancel }
}
