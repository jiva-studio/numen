/**
 * The base of a window made as `createWindow` makes it, with the foundation, the frame, the picker
 * and the item lists it is made over, for a test that wires the later parts of the window by hand.
 */
import { createWindowFrameControls } from '@numen/plugin-loader'
import { useWindowFrame } from '@numen/workbench'
import type { WindowApi } from '@/app/window/createWindowApi'
import { createWindowBase } from '@/app/window/createWindowBase'
import { createWindowFoundation } from '@/app/window/createWindowFoundation'
import { createPickerSession } from '@/features/command-palette'
import { createCommandItemLists } from '@/features/plugin-commands'

export function createTestWindowBase(api: WindowApi) {
  const foundation = createWindowFoundation(api)
  const frame = useWindowFrame(createWindowFrameControls(api.window.frameRuntime))
  const picker = createPickerSession()
  const itemLists = createCommandItemLists({
    listLists: api.plugins.declaredCommands.listDeclaredItemLists,
    readFileKinds: api.vault.file.getFileKinds,
  })
  return {
    ...createWindowBase({ api, foundation, picker, itemLists }),
    foundation: { ...foundation, api, frame },
    picker,
    itemLists,
  }
}
