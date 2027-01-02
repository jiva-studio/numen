/**
 * The state the host keeps for a view of NOTE_EDITOR: the note of the mount, held in the window's
 * store of open notes under an id of its own.
 */
import { NOTE_EDITOR, type NoteEditorContext } from '@numen/plugin-sdk'
import type { ViewStateFactory } from '../views'
import { createNoteEditorViewState } from './customTabBuffer'
import type { TabKindHost } from './noteHost'

/**
 * Answers the state of a mount of NOTE_EDITOR and nothing for another capability. It throws where
 * the window keeps no store of notes.
 */
export function createViewStateFactory(
  deps: Pick<TabKindHost, 'kinds' | 'vault' | 'window'>,
): ViewStateFactory {
  let mountCount = 0
  return (capability, context) => {
    if (capability !== NOTE_EDITOR) return undefined
    const buffer = deps.kinds.getNoteBuffer()
    if (!buffer)
      throw new Error(`This window keeps no store of notes for a view of "${NOTE_EDITOR}"`)
    mountCount += 1
    const { path, createNoteView } = context as NoteEditorContext
    const note = createNoteEditorViewState(
      { targetPath: path, id: `view:${NOTE_EDITOR}:${mountCount}`, buffer },
      deps,
    )
    if (!createNoteView) return note
    return {
      ...note,
      ...createNoteView(note),
      get path() {
        return note.path
      },
    }
  }
}
