import type { Ref } from 'vue'
import type { VaultsClient } from '../api/vaults'
import type { StatusStore } from '../model/statusStore'

export interface VaultsViewProps {
  client?: VaultsClient
  now?: () => Date
  getVault?: (remoteId: string) => void
  knownRowCount?: Ref<number>
  store?: Pick<StatusStore, 'change' | 'refresh'> | undefined
  hasVault?: Ref<boolean>
  createVault?: (() => void) | undefined
}
