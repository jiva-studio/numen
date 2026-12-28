/**
 * Pure state definitions, events, and effects of one open file: its editing and its auto-save.
 */
import type { BufferState, FileText } from '@numen/plugin-host'
import type { PathRename } from '@/shared/lib/paths'

/**
 * The errors a keystroke is worth trying again after.
 */
export const RETRYABLE_ERRORS: readonly string[] = [
  'tooLarge',
  'bodyUnwritable',
  'unreachable',
  'changed',
]

/**
 * What a tab holds. `editorText` is the text the editor last answered, and `isEdited` tells that
 * the person has changed it since. A text sent to the core with no answer is unanswered until it is
 * known whether the core wrote it. A file that changed during a write is read after the write.
 */
export interface Tab {
  readonly path: string
  readonly savedText: string | null
  readonly revision: string | null
  readonly editorText: string
  readonly isEdited: boolean
  readonly pendingWrite: string | null
  readonly unansweredText: string | null
  readonly hasPendingWrite: boolean
  readonly hasPendingRead: boolean
  readonly isDeleted: boolean
  readonly since: number | null
  readonly reading: number
  readonly error: string | null
}

export type State = BufferState['status']

/** Dirty is what is shown differing from what is known to be written, or not yet compared with it. */
export const isDirty = (tab: Tab): boolean =>
  tab.unansweredText !== null || tab.isEdited || tab.editorText !== tab.savedText

/** The tab with the text of its editor, which is asked for only after an edit. */
export const takeText = (tab: Tab, getText: () => string): Tab =>
  tab.isEdited ? { ...tab, editorText: getText(), isEdited: false } : tab

/**
 * The predicates are read in order, so a tab is in exactly one state.
 */
export const getState = (tab: Tab): State => {
  if (tab.error) return 'stuck'
  if (tab.savedText === null) return 'loading'
  if (tab.isDeleted) return 'gone'
  if (tab.pendingWrite !== null) return 'saving'
  if (isDirty(tab)) return 'unsaved'
  return 'clean'
}

/** What a read answers. */
export type ReadResult =
  | { readonly kind: 'body'; readonly body: string; readonly at: string }
  | { readonly kind: 'missing' }
  | { readonly kind: 'error'; readonly error: string }

/**
 * What a write answers. Missing is a file that is gone from the path written; unanswered is a write
 * that was sent and got no answer.
 */
export type WriteResult =
  | { readonly kind: 'ok'; readonly at: string }
  | { readonly kind: 'missing'; readonly path: string }
  | { readonly kind: 'unanswered' }
  | { readonly kind: 'error'; readonly error: string }

/** An event that a tab handles. */
export type Event =
  | { readonly kind: 'read'; readonly generation: number; readonly answer: ReadResult }
  | { readonly kind: 'edited'; readonly at: number }
  | { readonly kind: 'timerFired' }
  | { readonly kind: 'checked'; readonly written: FileText | null }
  | { readonly kind: 'written'; readonly answer: WriteResult }
  | {
      readonly kind: 'changed'
      readonly paths: readonly string[]
      readonly renamed: readonly PathRename[]
    }
  | { readonly kind: 'save' }
  | { readonly kind: 'flush' }
  | { readonly kind: 'keepLocal' }
  | { readonly kind: 'takeFile' }
  | { readonly kind: 'close' }
  | { readonly kind: 'resumeClose' }

/** What should be done. */
export type Effect =
  | { readonly kind: 'read'; readonly path: string; readonly generation: number }
  | {
      readonly kind: 'write'
      readonly path: string
      readonly body: string
      readonly baseline: FileText | null
      readonly unansweredText: string | null
    }
  | { readonly kind: 'startTimer'; readonly after: number }
  | { readonly kind: 'cancelTimer' }
  | { readonly kind: 'replace'; readonly body: string }
  | { readonly kind: 'keepOpen' }
  | { readonly kind: 'close' }

export interface Transition {
  readonly tab: Tab
  readonly effects: readonly Effect[]
}

/** A tab as it opens: nothing read yet, and the first read issued. */
export const openTab = (path: string): Transition => ({
  tab: {
    path,
    savedText: null,
    revision: null,
    editorText: '',
    isEdited: false,
    pendingWrite: null,
    unansweredText: null,
    hasPendingWrite: false,
    hasPendingRead: false,
    isDeleted: false,
    since: null,
    reading: 1,
    error: null,
  },
  effects: [{ kind: 'read', path, generation: 1 }],
})
