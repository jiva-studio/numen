import { createDownloadClient } from '@numen/core-client'
import { asFailure } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { createFindText } from './search'
import { compareVaultFiles, createVaultFile, type FileApi, type VaultFile } from '../lib/file'

/** The calls of the file service, and the search of the text of the files, over `clients`, in the window's own types. */
export function createFileApi({ files, search }: Pick<MobileClients, 'files' | 'search'>): FileApi {
  const downloadClient = createDownloadClient(files)
  return {
    async listVaultFiles() {
      const found = new Map<string, VaultFile>()
      const folders = ['']
      for (let folder = folders.pop(); folder !== undefined; folder = folders.pop()) {
        const answer = await files.listFiles({ path: folder })
        for (const entry of answer.entries) {
          if (entry.isFolder) folders.push(entry.path)
          else found.set(entry.path, createVaultFile(entry.path, entry.isNote, entry.isAbsent))
        }
      }
      return [...found.values()].sort(compareVaultFiles)
    },
    fetchFile: async (path) => {
      const answer = await downloadClient.fetchFile(path)
      return answer.ok ? answer : asFailure(answer.error.message)
    },
    dropDownload: async (path) => {
      const answer = await downloadClient.dropDownload(path)
      return answer.ok ? answer : asFailure(answer.error.message)
    },
    findText: createFindText(search),
  }
}
