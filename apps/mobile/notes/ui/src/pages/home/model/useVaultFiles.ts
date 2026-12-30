import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import type { FileApi, VaultFile } from '@/entities/file'
import { useVaultChanges, type WatchVaultChanges } from '@/entities/vault'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * The files of the vault, listed on mount and again on every change of the vault, which is then passed to `onChange`.
 * A failure to list is reported to `onFailure`, and the files listed before stay.
 */
export function useVaultFiles(
  api: FileApi,
  watch: WatchVaultChanges,
  onFailure: (failure: ActionFailure) => void,
  onChange: (event: VaultChangeEvent) => void = () => undefined,
) {
  const files = shallowRef<readonly VaultFile[]>([])
  const isLoading = ref(true)
  const reportFailed = createFailureReporter(onFailure)
  let latestList: object | undefined

  const list = async (): Promise<void> => {
    const mine = {}
    latestList = mine
    try {
      const listed = await api.listVaultFiles()
      if (mine === latestList) files.value = listed
    } catch (why) {
      if (mine === latestList) reportFailed(t('home.filesNotListed'), formatCallClause(why))
    } finally {
      if (mine === latestList) isLoading.value = false
    }
  }

  const listInBackground = (): void => runInBackground(list(), reportFailure)
  listInBackground()
  useVaultChanges(watch, (event) => {
    listInBackground()
    onChange(event)
  })
  onBeforeUnmount(() => {
    latestList = undefined
  })

  return {
    files,
    isLoading,
    /** Lists the files again; `isLoading` holds until they are listed. */
    reload: (): void => {
      isLoading.value = true
      listInBackground()
    },
    /** Marks whether the file at `path` is on the phone, until the next listing says otherwise. */
    setAbsent: (path: string, isAbsent: boolean): void => {
      files.value = files.value.map((file) => (file.path === path ? { ...file, isAbsent } : file))
    },
  }
}
