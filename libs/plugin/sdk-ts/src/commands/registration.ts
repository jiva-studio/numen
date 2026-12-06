import type { NoteType } from '../workspace'
import type { CommandItem, CommandTarget } from './commands'

// CommandNote is what a command runs over, as its handler gets it: the target of the run, the note
// in front where the run names none, and the type the vault files it as. Its path is empty where
// there is none.
export interface CommandNote extends CommandTarget {
  readonly type: NoteType
}

// CommandRegistration binds the handler of a command the manifest declares under `contributes.commands`.
// The title, icon and scope are read from the declaration. A handler registered for an id the
// manifest does not declare is never listed. The handler gets the id of the item picked, and the values of
// the arguments by their declared names, empty when none were given.
export interface CommandRegistration {
  id: string
  handler: (
    note: CommandNote,
    itemId?: string,
    values?: Readonly<Record<string, string>>,
  ) => void | Promise<void>
  listItems?: (target: CommandTarget) => readonly CommandItem[] | Promise<readonly CommandItem[]>
}
