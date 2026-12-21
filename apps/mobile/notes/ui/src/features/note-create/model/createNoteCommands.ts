/**
 * The commands a plugin runs on the phone. There is one: making a note, which the phone does as its own Create does,
 * by asking for the title in the search, so the run makes nothing yet and answers no path.
 */
import type { CommandsHost } from '@numen/plugin-host'

const CREATE_NOTE = 'app:note.create'

export function createNoteCommands(askNewNote: () => void): CommandsHost {
  return {
    getIds: () => [CREATE_NOTE],
    watch: (handler) => {
      handler([CREATE_NOTE])
      return { dispose: () => undefined }
    },
    listItems: () => Promise.resolve([]),
    run: (command) => {
      if (command === CREATE_NOTE) askNewNote()
      return Promise.resolve('')
    },
  }
}
