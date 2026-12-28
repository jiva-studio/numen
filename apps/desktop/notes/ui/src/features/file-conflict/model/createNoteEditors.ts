/**
 * Editing and flushing for open notes.
 */
import {
  useOpenNotes,
  flattenOpenNotes,
  createNoteWriter,
  type NoteBufferApi,
  type NoteMakingApi,
} from '@/entities/note'
import type { QuitApi } from '@/entities/window'
import type { WindowTabs } from '@/entities/tab'
import { createOpenBuffers } from '@/shared/model/buffer'
import type { MessageLog } from '@/shared/model/notices/messages'
import { createFileFlush } from './flush'
import { createBufferFlushHandler } from './bufferFlush'

/** The calls the notes are read, written and made through, and the quit of the window. */
interface NoteEditorsApi {
  readonly notes: NoteBufferApi
  readonly noteMaking: NoteMakingApi
  readonly quit: QuitApi
}

export interface NoteEditorsDeps {
  readonly api: NoteEditorsApi
  readonly log: MessageLog
  readonly windowTabs: Pick<WindowTabs, 'tabs'>
  readonly isReadOnly?: (() => boolean) | undefined
}

/** What the store of the notes of the window reads and releases of the notes it opens. */
type OpenNotes = Pick<
  ReturnType<typeof flattenOpenNotes>,
  'has' | 'getPath' | 'flushPending' | 'discard' | 'getOpenIds'
>

function createNoteStore(notes: OpenNotes, windowTabs: Pick<WindowTabs, 'tabs'>) {
  return {
    has: (id: string) => notes.has(id),
    getPath: (id: string) => notes.getPath(id),
    getTitle: (id: string) =>
      windowTabs.tabs.tabs.value.find((one) => one.id === id)?.title || notes.getPath(id),
    flushPending: (id: string) => notes.flushPending(id),
    close: (id: string) => notes.discard(id),
    getTabAt: (path: string) => notes.getOpenIds().find((id) => notes.getPath(id) === path) ?? null,
  }
}

export function createNoteEditors({ api, log, windowTabs, isReadOnly }: NoteEditorsDeps) {
  const buffers = createOpenBuffers()
  const notes = flattenOpenNotes(useOpenNotes(api.notes, buffers, isReadOnly ? { isReadOnly } : {}))
  const noteMaking = createNoteWriter(api.noteMaking, log.getWriter('made'))
  const fileFlush = createFileFlush(api.quit)
  fileFlush.addHandler(createBufferFlushHandler(buffers))

  const store = createNoteStore(notes, windowTabs)

  return {
    buffers,
    notes,
    making: noteMaking,
    fileFlush,
    store,
    getTitle: (id: string): string => (store.has(id) ? store.getTitle(id) : id),
    close: (): void => fileFlush.close(),
  }
}
