/**
 * File domain conversions between schema representations and window models.
 */
import { findErrorCode, isStaleAnswer } from '@numen/core-client'
import { formatFingerprint, type FileFailure, type FileText } from '@numen/plugin-loader'
import { asFailure, asValue, type Result } from '@numen/result'
import { mapNoteType } from '@/shared/api/wire'
import type { Entry } from '@/shared/model/fileTypes'

interface EntryWire {
  readonly path: string
  readonly name: string
  readonly isFolder: boolean
  readonly isNote: boolean
  readonly type: string
  readonly tabKind?: string
  readonly modifiedUnixMs?: bigint | number
  readonly isAbsent?: boolean
  readonly provider?: string
}

/** One row of a listing, kept as the plain value the window carries it as. */
export const mapEntry = (one: EntryWire): Entry => ({
  path: one.path,
  name: one.name,
  isFolder: one.isFolder,
  isNote: one.isNote,
  type: mapNoteType(one.type),
  ...(one.tabKind ? { tabKind: one.tabKind } : {}),
  ...(one.modifiedUnixMs ? { modifiedAt: Number(one.modifiedUnixMs) } : {}),
  ...(one.isAbsent ? { isAbsent: true } : {}),
  ...(one.provider ? { provider: one.provider } : {}),
})

interface FileStatWire {
  readonly path: string
  readonly size: bigint
  readonly mtime: bigint
  readonly hash?: string
  readonly version?: bigint
}

/** What a whole text file read returned: its text and the fingerprint of the file, or why it was not read. */
export const mapTextRead = (from: {
  error?: number | undefined
  text?: string | undefined
  fileStat?: FileStatWire | undefined
}): Result<FileText, FileFailure> => {
  const error = findErrorCode(from)
  if (error) return asFailure(error)
  return asValue({ text: from.text ?? '', at: formatFingerprint(from.fileStat) ?? '' })
}

/** What a whole text file write returned. A file that moved past its baseline has changed. */
export const mapTextWrite = (from: {
  error?: number | undefined
  fileStat?: FileStatWire | undefined
}): Result<string, FileFailure> => {
  if (isStaleAnswer(from)) return asFailure('changed')
  const error = findErrorCode(from)
  if (error) return asFailure(error)
  return asValue(formatFingerprint(from.fileStat) ?? '')
}
