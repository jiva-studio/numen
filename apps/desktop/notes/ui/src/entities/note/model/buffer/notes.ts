/**
 * Tabs and mounted views of the same path share the text and its writes.
 */
import { shallowReactive, shallowRef, type ShallowRef } from 'vue'
import type { OpenBuffer } from '@numen/plugin-host'
import type { OpenBuffers } from '@/shared/model/buffer'
import { convertErrorCode } from './errorCode'
import { createNoteEditor, type NoteBufferApi } from './noteEditor'
import type { OpenNote, OpenNotesOptions } from './types'
import { t } from '@/shared/lib/t'

/** A note in the store: its open file, and the text on screen. */
interface StoredNote {
  readonly buffer: OpenBuffer
  readonly body: ShallowRef<string>
  readonly ids: Set<string>
  closing?: string
}

type StoredNotes = Map<string, StoredNote>

function createNoteOpening(
  notes: StoredNotes,
  api: NoteBufferApi,
  buffers: Pick<OpenBuffers, 'open'>,
) {
  const open = (id: string, path: string = id): void => {
    if (notes.has(id)) return
    for (const note of notes.values()) {
      if (note.buffer.state.value.path !== path) continue
      note.ids.add(id)
      notes.set(id, note)
      return
    }
    const body = shallowRef('')
    const ids = new Set([id])
    const buffer = buffers.open({
      path,
      editor: createNoteEditor(api, body),
      getName: () => ids.values().next().value ?? path,
      onClosed: () => {
        const latest = buffer.state.value.path
        for (const member of ids) notes.delete(member)
        for (const member of ids) {
          if (note.closing && member !== note.closing) open(member, latest)
        }
      },
    })
    const note: StoredNote = { buffer, body, ids }
    notes.set(id, note)
  }

  const release = (id: string): StoredNote | undefined => {
    const note = notes.get(id)
    if (!note) return undefined
    if (note.ids.size === 1) return note
    note.ids.delete(id)
    notes.delete(id)
    return undefined
  }

  /** Closes a note without writing it, when its file was moved to the trash. */
  const discard = (id: string): void => release(id)?.buffer.discard()

  async function close(id: string): Promise<boolean> {
    const note = release(id)
    if (!note) return true
    note.closing = id
    const closed = await note.buffer.close()
    if (!closed) delete note.closing
    return closed
  }

  return {
    open,
    reload: (id: string, path: string = id): void => {
      if (notes.get(id)?.buffer.state.value.hasUnsavedText) return
      discard(id)
      open(id, path)
    },
    close,
    discard,
  }
}

function createNoteEditing(notes: StoredNotes) {
  return {
    setBody: (id: string, body: string): void => {
      const note = notes.get(id)
      if (!note) return
      note.body.value = body
      note.buffer.recordEdit()
    },
    save: (id: string): void => notes.get(id)?.buffer.save(),
    flushPending: (id: string): Promise<void> => notes.get(id)?.buffer.flush() ?? Promise.resolve(),
    keep: (id: string): void => notes.get(id)?.buffer.keep(),
    take: (id: string): void => notes.get(id)?.buffer.take(),
  }
}

function createNoteQueries(notes: StoredNotes, isReadOnly: () => boolean) {
  const getState = (id: string) => notes.get(id)?.buffer.state.value

  return {
    getPath: (id: string): string => getState(id)?.path ?? id,
    has: (id: string): boolean => notes.has(id),
    getOpenNote: (id: string): OpenNote => {
      const state = getState(id)
      return {
        path: state?.path ?? '',
        body: notes.get(id)?.body.value ?? '',
        state: state?.status ?? 'loading',
        error: state?.error ? convertErrorCode(state.error) : null,
        isReadOnly: isReadOnly(),
      }
    },
    getOpenIds: (): readonly string[] => [...notes.keys()],
    /** Whether the note has text that a failed write or a deleted file left out of the vault. */
    hasUnsavedText: (id: string): boolean => getState(id)?.hasUnsavedText ?? false,
    getErrorMessage: (id: string): string => {
      const error = getState(id)?.error
      return error ? t(`noteErrors.${convertErrorCode(error)}`) : ''
    },
  }
}

export function useOpenNotes(
  api: NoteBufferApi,
  buffers: Pick<OpenBuffers, 'open'>,
  how: OpenNotesOptions = {},
) {
  const notes: StoredNotes = shallowReactive(new Map<string, StoredNote>())

  return {
    opening: createNoteOpening(notes, api, buffers),
    editing: createNoteEditing(notes),
    queries: createNoteQueries(notes, how.isReadOnly ?? (() => false)),
  }
}

type OpenNotes = ReturnType<typeof useOpenNotes>

/** The open notes as one object of the functions of all parts, as a plugin is handed them. */
export function flattenOpenNotes({ opening, editing, queries }: OpenNotes) {
  return { ...opening, ...editing, ...queries }
}
