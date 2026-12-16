import { createDownloadClient } from '@numen/core-client'
import { asFailure } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import type { FileApi } from '../lib/file'

/** The calls of the file service over `files`, in the window's own types. */
export function createFileApi(files: MobileClients['files']): FileApi {
  const downloadClient = createDownloadClient(files)
  return {
    async listFiles(folder) {
      const answer = await files.listFiles(folder === '' ? {} : { path: folder })
      return answer.entries.map((entry) => ({
        path: entry.path,
        name: entry.name,
        isFolder: entry.isFolder,
        isAbsent: entry.isAbsent,
      }))
    },
    fetchFile: async (path) => {
      const answer = await downloadClient.fetchFile(path)
      return answer.ok ? answer : asFailure(answer.error.message)
    },
    dropDownload: async (path) => {
      const answer = await downloadClient.dropDownload(path)
      return answer.ok ? answer : asFailure(answer.error.message)
    },
  }
}
