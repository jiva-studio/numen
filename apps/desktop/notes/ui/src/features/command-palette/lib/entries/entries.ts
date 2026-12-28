/**
 * The actions that make a note under the words typed in the search.
 *
 * They are offered on every row of the search. What is in front is what the
 * note can be nested under as it is made. Each action is the id of the command
 * that makes the note.
 */
import { COMMAND, type CommandTarget } from '@/shared/model/command'
import { t } from '@/shared/lib/t'

/** What the actions that create a note are made from. */
export interface CreateNoteOptions {
  readonly text: string
  readonly target: CommandTarget
}

export interface CreateNoteAction {
  readonly id: string
  readonly text: string
}

/**
 * The actions that make a note under the words typed, none where nothing was typed.
 * The relations to the note in front are offered only when a note is in front.
 */
export const getCreateNoteActions = (options: CreateNoteOptions): readonly CreateNoteAction[] => {
  const { text, target } = options
  const name = text.trim()
  if (!name) return []
  const relations = target.path
    ? [
        { id: COMMAND.createChildNote, text: t('palette.createAsChild', { name }) },
        { id: COMMAND.createParentNote, text: t('palette.createAsParent', { name }) },
        { id: COMMAND.createJumpNote, text: t('palette.createAsJump', { name }) },
      ]
    : []
  return [{ id: COMMAND.createNote, text: t('palette.createNote', { name }) }, ...relations]
}
