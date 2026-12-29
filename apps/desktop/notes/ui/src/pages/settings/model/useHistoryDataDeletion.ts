import { ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { InstallationPlugin } from '../types'

/** The id the history is declared under among the data of a vault. */
const HISTORY_DATA_ID = 'history'

/**
 * The deletion of the history of the shown vault, which the person confirms before it is asked for. `problem` says
 * why the last one did not happen.
 */
export function useHistoryDataDeletion(files: InstallationPlugin['files']) {
  const isAsking = ref(false)
  const problem = ref('')

  function ask(): void {
    isAsking.value = true
  }

  function cancel(): void {
    isAsking.value = false
  }

  function confirm(): void {
    isAsking.value = false
    runInBackground(remove(), reportFailure)
  }

  async function remove(): Promise<void> {
    problem.value = await files.deletePluginData(HISTORY_DATA_ID)
  }

  return { isAsking, problem, ask, cancel, confirm }
}
