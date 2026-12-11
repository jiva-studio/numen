import type { Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import type { FileApi } from '../lib/file'

async function run(call: () => Promise<unknown>): Promise<Result<null>> {
  try {
    await call()
    return { ok: true, value: null }
  } catch (failure) {
    return { ok: false, error: formatError(failure) }
  }
}

/** The calls of the file service over `files`, in the window's own types. */
export function createFileApi(files: MobileClients['files']): FileApi {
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
    fetchFile: (path) => run(() => files.fetchFile({ path })),
    dropDownload: (path) => run(() => files.dropDownload({ path })),
  }
}
