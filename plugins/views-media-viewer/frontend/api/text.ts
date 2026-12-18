/**
 * The text of a recording as the shared command `app:file.createText` creates it: the handlers of
 * the command over the file, and the run of it.
 */
import {
  getFileStem,
  type CommandItem,
  type CommandsHost,
  type CommandTarget,
} from '@numen/plugin-sdk'
import { CREATE_TEXT } from './createText'

const getTarget = (path: string): CommandTarget => ({
  path,
  title: getFileStem(path),
  isFolder: false,
  others: [],
  tab: '',
})

export function createTextCommand(getCommands: () => CommandsHost | undefined) {
  return {
    listTextItems: async (path: string): Promise<readonly CommandItem[]> =>
      (await getCommands()?.listItems(CREATE_TEXT, getTarget(path))) ?? [],
    createText: async (path: string, itemId?: string): Promise<void> => {
      await getCommands()?.run(CREATE_TEXT, getTarget(path), itemId)
    },
  }
}
