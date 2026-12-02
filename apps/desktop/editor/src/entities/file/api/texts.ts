/**
 * The calls of the file service that read and write whole files of the vault as text.
 */
import { parseFingerprint } from '@numen/core-client'
import type { FileFailure, FileText } from '@numen/plugin-loader'
import type { Result } from '@numen/result'
import type { WindowClients } from '@/shared/api/clients'
import { mapTextRead, mapTextWrite } from './fileWords'

export const createTextFileApi = (files: WindowClients['files']) => ({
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
})

export type TextFileApi = ReturnType<typeof createTextFileApi>
