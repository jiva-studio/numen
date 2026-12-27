/**
 * A core that holds notes, as a test scripts it, answered through the real note client: the call
 * is encoded, sent over the router transport and mapped back by the entity's own `api`, so only
 * the answers are the test's.
 */
import { NOTE_ERROR_CODE, parseFingerprint, type NoteErrorCodeValue } from '@numen/core-client'
import type { CoreAnswers } from '@numen/core-client/testing'
import { formatFingerprint } from '@numen/plugin-host'
import { createNoteApi, type NoteApi } from '@/entities/note'
import { asFailure, asValue, type Result } from '@numen/result'
import { createAnsweredClients } from './coreAnswers'

/** What a read or a write of a note returned: its prose and the file it is in, or why it is not. */
export type NoteAnswer = Result<{ readonly body: string; readonly at?: string }, string>

/** The reads and writes of notes a test answers. */
export interface NoteCore {
  read(path: string): Promise<NoteAnswer>
  write(
    path: string,
    body: string,
    observed: { readonly prose: string; readonly stat: string } | null,
    isOtherVersionKept: boolean,
  ): Promise<NoteAnswer>
}

const CODES: Record<string, NoteErrorCodeValue> = {
  notFound: NOTE_ERROR_CODE.NOT_FOUND,
  notANote: NOTE_ERROR_CODE.NOT_A_NOTE,
  notText: NOTE_ERROR_CODE.NOT_TEXT,
  tooLarge: NOTE_ERROR_CODE.TOO_LARGE,
  bodyUnwritable: NOTE_ERROR_CODE.BODY_UNWRITABLE,
  unreadable: NOTE_ERROR_CODE.UNREADABLE,
  alreadyExists: NOTE_ERROR_CODE.ALREADY_EXISTS,
  invalidName: NOTE_ERROR_CODE.INVALID_NAME,
  changed: NOTE_ERROR_CODE.CONFLICT,
  readOnly: NOTE_ERROR_CODE.READ_ONLY,
}

const toWire = (answer: NoteAnswer) => {
  if (answer.ok) {
    const { body, at: stat } = answer.value
    return { body, ...(stat === undefined ? {} : { fileStat: parseFingerprint(stat) }) }
  }
  const error = CODES[answer.error]
  if (error === undefined) throw new Error(`no error code is named ${answer.error}`)
  return { error }
}

/**
 * The answers of a core that reads and writes notes as `core` says. A file is named by
 * `<size> <modified> <path>`, as the window carries it.
 */
export const createNoteAnswers = (core: Partial<NoteCore>): CoreAnswers => {
  const { read, write } = core
  const notes: NonNullable<CoreAnswers['notes']> = {}
  if (read) notes.readNote = async (request) => toWire(await read(request.path))
  if (write) {
    notes.writeNote = async (request) =>
      toWire(
        await write(
          request.path,
          request.body,
          request.baseline
            ? {
                prose: request.baseline.prose,
                stat: formatFingerprint(request.baseline.fileStat) ?? '',
              }
            : null,
          request.isOtherVersionKept,
        ),
      )
  }
  return { notes }
}

/** The note calls of a window whose core reads and writes notes as `core` says. */
export const answerNotes = (core: Partial<NoteCore>): NoteApi =>
  createNoteApi(createAnsweredClients(createNoteAnswers(core)).notes)

/** The file a note with this prose is in. */
export const statFile = (body: string): string => `1:0: 1 at:${body}`

const isObservedProse = (body: string, observed: Parameters<NoteCore['write']>[2]): boolean =>
  body === observed?.prose || statFile(body) === observed?.stat

/**
 * Notes held in memory, and what the core answers about them. A note that is not as the caller
 * observed it is answered as changed; for a caller that keeps the other version its prose goes to
 * `copies` and the note is written.
 */
export function createNoteFiles(overrides: Partial<NoteCore> = {}) {
  const files = new Map<string, string>()
  const wrote: { path: string; body: string }[] = []
  const copies: { path: string; body: string }[] = []
  const core: NoteCore = {
    read: (path) => {
      const body = files.get(path)
      return Promise.resolve(
        body === undefined ? asFailure('notFound') : asValue({ body, at: statFile(body) }),
      )
    },
    write: (path, body, observed, isOtherVersionKept) => {
      wrote.push({ path, body })
      const existing = files.get(path)
      if (observed && existing === undefined) return Promise.resolve(asFailure('notFound'))
      if (existing !== undefined && !isObservedProse(existing, observed)) {
        if (!isOtherVersionKept) return Promise.resolve(asFailure('changed'))
        if (existing !== body) copies.push({ path, body: existing })
      }
      files.set(path, body)
      return Promise.resolve(asValue({ body: '', at: statFile(body) }))
    },
    ...overrides,
  }
  return { core, files, wrote, copies }
}
