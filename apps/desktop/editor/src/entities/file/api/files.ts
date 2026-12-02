/**
 * The calls of the file service: what a folder holds, which file is which, and what moves or
 * leaves the vault.
 */
import { findErrorCode, parseFingerprint } from '@numen/core-client'
import type { FileFailure, FileText } from '@numen/plugin-loader'
import { asFailure, asValue, type ErrorCode, type Result } from '@numen/result'
import type { WindowClients } from '@/shared/api/clients'
import { mapMoveResult, mapNoteType } from '@/shared/api/wire'
import type { Entry, FileKind, Movement, RemoveResult } from '@/shared/model/fileTypes'
import { mapEntry, mapTextRead, mapTextWrite } from './fileWords'

/** The calls of the file service over `files`. */
export const createFileApi = (files: WindowClients['files']) => ({
  /** A file or folder moved out of the vault into the trash, from which it can be restored. */
  removeFile: async (path: string): Promise<RemoveResult> => {
    const answer = await files.removeFile({ path })
    const error = findErrorCode(answer)
    if (error) return asFailure(error)
    return asValue({ trashed: answer.trashPath, dangling: answer.danglingNotes })
  },

  /** Takes the bytes of a downloaded file off this device; the file is listed as absent again. */
  dropDownload: async (path: string): Promise<void> => {
    await files.dropDownload({ path })
  },

  /** Deletes everything the vault's trash holds for good; how many paths could not be deleted. */
  emptyTrash: async (): Promise<number> => (await files.emptyTrash({})).failedPaths.length,

  /**
   * What one folder of the vault holds, in the order to draw it: folders first and then files, each
   * group by name with case ignored. The root is the empty path, and hidden files are in none of
   * the answers.
   */
  listFiles: async (folder: string): Promise<readonly Entry[]> =>
    (await files.listFiles({ path: folder })).entries.map(mapEntry),

  /**
   * A file or a folder filed somewhere else. The last segment of `to` is what it is called from now
   * on, so a name changed within one folder is a move.
   */
  moveFile: async (from: string, to: string): Promise<Movement> => {
    const answer = await files.moveFile({ from, to })
    const error = findErrorCode(answer)
    if (error) return asFailure(error)
    return asValue(answer.moveResult ? mapMoveResult(answer.moveResult) : null)
  },

  /** An empty folder. The folders above it are made with it. */
  createFolder: async (path: string): Promise<Result<null, ErrorCode>> => {
    const error = findErrorCode(await files.createFolder({ path }))
    return error ? asFailure(error) : asValue(null)
  },

  /** A whole file of the vault as UTF-8 text, as it is on disk, with the fingerprint of the file. */
  readTextFile: async (path: string): Promise<Result<FileText, FileFailure>> =>
    mapTextRead(await files.readTextFile({ path })),

  /**
   * A whole file of the vault replaced with text, if it is still the file of the fingerprint `baseline`;
   * null writes over whatever is there. The value is the fingerprint of the file written.
   */
  writeTextFile: async (
    path: string,
    text: string,
    baseline: string | null,
  ): Promise<Result<string, FileFailure>> =>
    mapTextWrite(
      await files.writeTextFile({
        path,
        text,
        ...(baseline === null ? {} : { baseline: parseFingerprint(baseline) }),
      }),
    ),

  /**
   * Kind is read from the vault itself, so a path not yet scanned returns what exists there; a path
   * with nothing at it is absent.
   */
  getFileKinds: async (paths: readonly string[]): Promise<ReadonlyMap<string, FileKind>> => {
    const answer = await files.listFileKinds({ paths: [...paths] })
    return new Map(
      answer.kinds.map((one) => [
        one.path,
        {
          isNote: one.isNote,
          type: mapNoteType(one.type),
          ...(one.tabKind ? { tabKind: one.tabKind } : {}),
          ...(one.properties && Object.keys(one.properties).length > 0
            ? { properties: one.properties }
            : {}),
        },
      ]),
    )
  },
})

export type FileApi = ReturnType<typeof createFileApi>
