import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause } from '@/shared/api/errors'
import { NumenCore, NO_APP, type NumenCorePlugin } from '@/shared/api/numenCore'
import { createFindSources, createFindText } from './search'
import { compareVaultFiles, createVaultFile, type FileApi, type VaultFile } from '../lib/file'

const NOT_SHARED = 'Numen cannot pass this file to another app'

async function changeDownload(
  call: () => Promise<{ readonly error: number; readonly detail: string }>,
): Promise<Result<null>> {
  try {
    const { error, detail } = await call()
    return error ? asFailure(detail || formatCodeClause(error)) : asValue(null)
  } catch (why) {
    return asFailure(formatCallClause(why))
  }
}

/**
 * The calls of the file service, and the search of the text of the files, over `clients`, in the window's own types. A
 * file opens in another app of the phone through `phone`, at its path under the folder of the open vault. The chats the
 * search finds are those of the plugin `chatHistory`.
 */
export function createFileApi(
  { files, search, vault }: Pick<MobileClients, 'files' | 'search' | 'vault'>,
  chatHistory: string,
  phone: Pick<NumenCorePlugin, 'openFile'> = NumenCore,
): FileApi {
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
    fetchFile: (path) => changeDownload(() => files.fetchFile({ path })),
    dropDownload: (path) => changeDownload(() => files.dropDownload({ path })),
    openInPhoneApp: async (path) => {
      let folder: string
      try {
        folder = (await vault.getVaultState({})).path.replace(/\/+$/, '')
      } catch (why) {
        return asFailure(formatCallClause(why))
      }
      try {
        await phone.openFile({ path: `${folder}/${path}` })
        return asValue(true)
      } catch (why) {
        return (why as { code?: unknown } | null)?.code === NO_APP
          ? asValue(false)
          : asFailure(NOT_SHARED)
      }
    },
    findText: createFindText(search),
    findSources: createFindSources(search, chatHistory),
  }
}
