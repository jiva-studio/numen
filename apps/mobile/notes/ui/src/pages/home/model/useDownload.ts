import { ref } from 'vue'
import { getFileTitle, type FileApi } from '@/entities/file'
import { formatCallClause } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { FAILURE_WORDS } from '../words'

/**
 * Downloads a file that is not on the phone before it opens, and removes the download of one. One download runs at
 * a time; `downloading` is its path. A failure is reported to `onFailure`.
 */
export function useDownload(
  api: Pick<FileApi, 'fetchFile' | 'dropDownload'>,
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  const downloading = ref('')

  /** Downloads the file at `path` and returns whether it is on the phone now. */
  async function download(path: string): Promise<boolean> {
    if (downloading.value !== '') return false
    downloading.value = path
    try {
      const answer = await api.fetchFile(path)
      if (!answer.ok) reportFailed(FAILURE_WORDS.notDownloaded(getFileTitle(path)), answer.error)
      return answer.ok
    } catch (why) {
      reportFailed(FAILURE_WORDS.notDownloaded(getFileTitle(path)), formatCallClause(why))
      return false
    } finally {
      downloading.value = ''
    }
  }

  /** Removes the bytes of the file at `path` from the phone and returns whether they are gone. */
  async function drop(path: string): Promise<boolean> {
    try {
      const answer = await api.dropDownload(path)
      if (!answer.ok) reportFailed(FAILURE_WORDS.downloadNotRemoved(getFileTitle(path)), answer.error)
      return answer.ok
    } catch (why) {
      reportFailed(FAILURE_WORDS.downloadNotRemoved(getFileTitle(path)), formatCallClause(why))
      return false
    }
  }

  return { downloading, download, drop }
}
