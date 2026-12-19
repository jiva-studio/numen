import { formatErrorMessage } from '@numen/plugin-sdk'
import { onScopeDispose, ref } from 'vue'
import type { AccountClient } from '../api/account'
import type { SaveFile } from '../api/saveFile'
import { WORDS as words } from '../../words'
import { createPoller, GLOBAL_TIMER, type Timer } from '../../api/polling'

const REFRESH_MS = 10_000

export interface AccountDataOptions {
  readonly client: AccountClient
  readonly saveFile: SaveFile
  readonly refreshMs?: number | undefined
  readonly timer?: Timer | undefined
}

/**
 * Whether this device has an identity and deleted its cloud data, kept up to date; the deletion of the cloud data and the
 * export of what the server holds. Each action answers false when it failed, and the reason is in `problem`.
 */
export function useAccountData(options: AccountDataOptions) {
  const { client, saveFile, refreshMs = REFRESH_MS, timer = GLOBAL_TIMER } = options
  const hasIdentity = ref<boolean | undefined>(undefined)
  const isDeleted = ref(false)
  const isBusy = ref(false)
  const problem = ref('')
  const isExporting = ref(false)
  const poller = createPoller({
    timer,
    delayMs: refreshMs,
    onFail: (failure) => {
      problem.value = formatErrorMessage(failure)
    },
  })

  async function read(): Promise<void> {
    const state = await client.getAccountState()
    hasIdentity.value = state.hasIdentity
    isDeleted.value = state.hasIdentity && state.isDeleted
  }

  /** Reads the state and keeps reading it. It answers false when the state is unreadable and the last one stays. */
  async function load(): Promise<boolean> {
    try {
      await read()
      return true
    } catch {
      return false
    } finally {
      poller.runAgain(load)
    }
  }

  async function run(action: () => Promise<void>): Promise<boolean> {
    problem.value = ''
    isBusy.value = true
    try {
      await action()
      return true
    } catch (failure) {
      problem.value = formatErrorMessage(failure)
      return false
    } finally {
      isBusy.value = false
    }
  }

  const remove = (): Promise<boolean> =>
    run(async () => {
      await client.deleteCloudData()
      isDeleted.value = true
    })

  const exportData = (): Promise<boolean> =>
    run(async () => {
      isExporting.value = true
      try {
        await saveFile(words.exportFileName, await client.exportAccountData())
      } finally {
        isExporting.value = false
      }
    })

  onScopeDispose(poller.stop)

  return {
    state: {
      hasIdentity,
      isDeleted,
      isBusy,
      problem,
      isExporting,
    },
    actions: { load, remove, exportData },
  }
}
