import { ref } from 'vue'
import type { FileApi } from '@/entities/file'
import { formatError } from '@/shared/api/errors'

/**
 * Downloads a file that is not on the phone before it opens, and removes the download of one. One download runs at
 * a time; `downloading` is its path. A failure is reported to `onError`.
 */
export function useDownload(
  api: Pick<FileApi, 'fetchFile' | 'dropDownload'>,
  onError: (text: string) => void,
) {
  const downloading = ref('')

  /** Downloads the file at `path` and returns whether it is on the phone now. */
  async function download(path: string): Promise<boolean> {
    if (downloading.value !== '') return false
    downloading.value = path
    try {
      const answer = await api.fetchFile(path)
      if (!answer.ok) onError(answer.error)
      return answer.ok
    } catch (why) {
      onError(formatError(why))
      return false
    } finally {
      downloading.value = ''
    }
  }

  /** Removes the bytes of the file at `path` from the phone and returns whether they are gone. */
  async function drop(path: string): Promise<boolean> {
    try {
      const answer = await api.dropDownload(path)
      if (!answer.ok) onError(answer.error)
      return answer.ok
    } catch (why) {
      onError(formatError(why))
      return false
    }
  }

  return { downloading, download, drop }
}
