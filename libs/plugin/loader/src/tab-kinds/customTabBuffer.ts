/**
 * The state of a plugin's note tab, and of a view of NOTE_EDITOR, bound to the window's store of open notes.
 *
 * The store writes after typing settles, against the file the tab last read. A file that changed on
 * disk under unsaved text pauses the saving until the person keeps their text or takes the file's;
 * a file that changed with nothing unsaved is shown at once, and a renamed file is followed.
 */
import { computed, onScopeDispose, shallowReactive, watch } from 'vue'
import type { Manifest } from '@numen/core-client'
import type { EditorHandle, NoteTabState } from '@numen/plugin-sdk'
import { extractFilename, stripMarkdownExtension } from './pane/pluginView'
import { createLineReveal } from './customTabReveal'
import type { NoteBuffer, TabKindHost } from './noteHost'

/** Whether the manifest declares the tab kind as the editor of the text of a note. */
export const isNoteEditorKind = (manifest: Manifest | undefined, kind: string): boolean =>
  manifest?.contributes?.tabKinds.some((one) => one.kind === kind && one.isNoteEditor) ?? false

const getDefaultName = (path: string): string => stripMarkdownExtension(extractFilename(path))

/** Why the saving of a note stopped: its file changed on disk, or is no longer there. */
export type FileConflict = 'stale' | 'gone' | null

const getFileConflict = (state: string): FileConflict =>
  state === 'stale' || state === 'gone' ? state : null

/** What a note tab reads of the window: the notes, how a link resolves, and the workspace that opens it. */
type LinkDeps = Pick<TabKindHost, 'vault' | 'window'>

export interface BufferedNoteOptions {
  readonly pluginId: string
  readonly title?: string
  readonly deps?: LinkDeps | undefined
}

/** One note a wikilink can name, as the editor offers it. */
interface LinkChoice {
  readonly title: string
  readonly type: 'note'
}

/** The note a buffered tab opens: its path, the id it has in the store, and the store. */
export interface BufferedNoteTarget {
  readonly targetPath: string
  readonly id: string
  readonly buffer: NoteBuffer
}

function createWikilinks(deps: LinkDeps | undefined, getPath: () => string) {
  return {
    search: async (query: string): Promise<readonly LinkChoice[]> =>
      ((await deps?.vault.getNotes()?.findNotes(query, 20)) ?? []).map((one) => ({
        title: one.title,
        type: 'note' as const,
      })),
    headings: async (noteTitle: string): Promise<readonly string[]> => {
      const notes = deps?.vault.getNotes()
      if (!notes) return []
      const found = noteTitle
        ? (await notes.findNotes(noteTitle, 5)).find(
            (one) => one.title.toLowerCase() === noteTitle.toLowerCase(),
          )?.path
        : getPath()
      if (!found) return []
      return ((await notes.getHeadings([found])).get(found) ?? []).map((one) => one.text)
    },
  }
}

function createLinkFollower(deps: LinkDeps | undefined, getPath: () => string) {
  return (address: string): void => {
    const workspace = deps?.window.getWorkspace()
    if (!deps || !workspace) return
    deps.vault
      .resolveLink(getPath(), address)
      .then((path) => {
        if (path) workspace.files.open(path, { placement: 'split' })
      })
      .catch(() => undefined)
  }
}

async function reloadNote(buffer: NoteBuffer, id: string, nextPath: string): Promise<string> {
  await buffer.flushPending(id).catch(() => undefined)
  buffer.reload(id, nextPath)
  return buffer.getOpenNote(id).path
}

/**
 * Opens the note at `targetPath` in the store under `id` and closes it there when the scope ends;
 * the store writes what is unsaved before it lets the note go. Answers the note as the store holds
 * it and the parts of a NoteTabState read from it, with links resolved from the path `getPath` gives.
 */
function openStoredNote(
  { targetPath, id, buffer }: BufferedNoteTarget,
  deps: LinkDeps | undefined,
  getPath: () => string,
) {
  buffer.open(id, targetPath)
  onScopeDispose(() => {
    buffer.close(id).catch(() => undefined)
  })

  const note = computed(() => buffer.getOpenNote(id))
  const lines = createLineReveal(() => note.value.state !== 'loading')

  const parts = {
    body: computed(() => note.value.body),
    isLoading: computed(() => note.value.state === 'loading'),
    errorMessage: computed(() => buffer.getErrorMessage(id)),
    wikilinks: createWikilinks(deps, getPath),
    followLink: createLinkFollower(deps, getPath),
    fileConflict: computed(() => getFileConflict(note.value.state)),
    isReadOnly: computed(() => note.value.isReadOnly === true),
    keepMine: () => buffer.keep(id),
    takeFile: () => buffer.take(id),
    attachEditor: (attached: EditorHandle | null): void => {
      lines.attach(attached)
    },
    revealLine: lines.reveal,
    measure: lines.measure,
    updateBody: (body: string) => buffer.setBody(id, body),
    save: () => buffer.save(id),
  }
  return { note, parts }
}

/**
 * The state of a plugin's note tab: the note at `targetPath`, held in the store under the tab id
 * while the tab's scope lasts, followed to a new path when its file is renamed.
 */
export function createBufferedNoteState(target: BufferedNoteTarget, options: BufferedNoteOptions) {
  const { targetPath, id, buffer } = target
  const { note, parts } = openStoredNote(target, options.deps, (): string => state.path)

  const state = shallowReactive({
    at: targetPath,
    path: targetPath,
    pluginId: options.pluginId,
    title: options.title || getDefaultName(targetPath),
    note: computed((): { path: string; body: string } => ({
      path: note.value.path || state.path,
      body: note.value.body,
    })),
    ...parts,
    navigate: (nextPath: string, nextTitle?: string): void => {
      if (!nextPath || nextPath === state.path) return
      const back = { path: state.path, title: state.title }
      reloadNote(buffer, id, nextPath)
        .then((kept) => {
          if (kept === back.path && kept !== state.path) setPath(back.path, back.title)
        })
        .catch(() => undefined)
      setPath(nextPath, nextTitle)
    },
  })

  function setPath(nextPath: string, nextTitle?: string): void {
    state.at = nextPath
    state.path = nextPath
    state.title = nextTitle || getDefaultName(nextPath)
  }

  watch(
    () => note.value.path,
    (moved) => {
      if (moved && moved !== state.path) setPath(moved)
    },
  )

  return state
}

/**
 * The state of a view of NOTE_EDITOR: the note at `targetPath`, held in the store under `id` while
 * the scope lasts, followed to a new path when its file is renamed.
 */
export function createNoteEditorViewState(
  target: BufferedNoteTarget,
  deps: LinkDeps | undefined,
): NoteTabState {
  const { note, parts } = openStoredNote(target, deps, (): string => state.path)
  const state = shallowReactive({ path: target.targetPath, ...parts })

  watch(
    () => note.value.path,
    (moved) => {
      if (moved) state.path = moved
    },
  )

  return state
}
