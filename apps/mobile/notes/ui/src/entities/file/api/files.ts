import { Code, ConnectError } from '@connectrpc/connect'
import { getProviderText } from '@numen/plugin-host'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, logFailure } from '@/shared/api/errors'
import { NumenCore, NO_APP, type NumenCorePlugin } from '@/shared/api/numenCore'
import { t } from '@/shared/lib/t'
import { createFindSources, createFindText } from './search'
import { compareVaultFiles, createVaultFile, type FileApi, type VaultFile } from '../lib/file'

/** The capability of the plugin that keeps the bytes of the absent files. */
const FILES_PROVIDER = 'files.provider'

type FileEntry = Awaited<ReturnType<MobileClients['files']['listFiles']>>['entries'][number]

interface DownloadAnswer {
  readonly error: number
  readonly detail: string
  readonly params: Readonly<Record<string, string>>
}

function readEntry(entry: FileEntry): VaultFile {
  const file = createVaultFile(entry.path, entry.isNote, entry.isAbsent)
  const modifiedUnixMs = Number(entry.modifiedUnixMs)
  return modifiedUnixMs > 0 ? { ...file, modifiedUnixMs } : file
}

async function changeDownload(call: () => Promise<DownloadAnswer>): Promise<Result<null>> {
  try {
    const { error, detail, params } = await call()
    if (!error) return asValue(null)
    const provided = getProviderText(FILES_PROVIDER, detail, params)
    if (provided) return asFailure(provided)
    logFailure(detail)
    return asFailure(formatCodeClause(error))
  } catch (why) {
    const reason = formatCallClause(why)
    const isInterrupted = ConnectError.from(why).code === Code.Unavailable
    return asFailure(isInterrupted ? t('file.downloadInterrupted') : reason)
  }
}

/**
 * The calls of the file service, and the search of the text of the files, over `clients`, in the window's own types. A
 * file opens in another app of the phone through `phone`, at its path under the folder of the open vault. The chats the
 * search finds are those of the plugin `chatHistory`. A refusal of the provider of the files is given in its
 * own words.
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
          else found.set(entry.path, readEntry(entry))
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
          : asFailure(t('file.notShared'))
      }
    },
    findText: createFindText(search),
    findSources: createFindSources(search, chatHistory),
  }
}
