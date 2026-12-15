/**
 * Note domain conversions between schema representations and window models.
 */
import { formatFingerprint } from '@numen/plugin-loader'
import {
  findErrorCode,
  isStaleAnswer,
  NAME_SOURCE,
  parseFingerprint,
  type NameSourceCode,
  type NoteErrorCodeValue,
} from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { NoteResult, WriteResult } from '../lib/note'

/**
 * Whether a rename wrote the title into the note, by the namer it was named
 * with.
 */
export const writes: Record<NameSourceCode, boolean> = {
  [NAME_SOURCE.UNSPECIFIED]: false,
  [NAME_SOURCE.FRONTMATTER]: true,
  [NAME_SOURCE.FILENAME]: false,
}

export const mapBaseline = (baseline: { prose: string; stat: string }) => ({
  prose: baseline.prose,
  fileStat: parseFingerprint(baseline.stat),
})

export const mapNoteResult = (from: {
  body?: string | undefined
  error?: NoteErrorCodeValue | undefined
  fileStat?: { path: string; size: bigint; mtime: bigint } | undefined
}): NoteResult => {
  const error = findErrorCode(from)
  if (error) return asFailure(error)
  const stat = formatFingerprint(from.fileStat)
  return asValue({
    body: from.body ?? '',
    ...(stat === undefined ? {} : { at: stat }),
  })
}

/** What a write returned. A file that moved past the caller has changed. */
export const mapWriteResult = (from: {
  body?: string | undefined
  error?: NoteErrorCodeValue | undefined
  fileStat?: { path: string; size: bigint; mtime: bigint } | undefined
  url?: string | undefined
  embed?: string | undefined
}): WriteResult => (isStaleAnswer(from) ? asFailure('changed') : mapNoteResult(from))
