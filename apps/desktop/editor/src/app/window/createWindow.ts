/**
 * The window composed in four steps, each made from the ones before: the base (the tabs, the
 * vault, the commands of the features), the plugins, the palettes, and the start. Every call to the
 * core goes over the transports the window is given.
 */
import { createWindowFrameControls } from '@numen/plugin-loader'
import { useWindowFrame } from '@numen/workbench'
import { createPickerSession } from '@/features/command-palette'
import { createCommandItemLists } from '@/features/plugin-commands'
import { followWindowScrollBars } from '@/features/scroll-bars'
import type { WindowTransports } from '@/shared/api/clients'
import { createWindowApi } from './createWindowApi'
import { createWindowBase } from './createWindowBase'
import { createWindowFoundation } from './createWindowFoundation'
import { createWindowPalettes } from './createWindowPalettes'
import { createWindowPlugins } from './createWindowPlugins'
import { createWindowStart, registerWindowControls } from './createWindowStart'

/** Everything the window is made of, made once and handed to what draws it. */
export const createWindow = (transports: WindowTransports) => {
  const api = createWindowApi(transports)
  const foundation = createWindowFoundation(api)
  const { log, rest, status, registry, connections, settingsRequests } = foundation
  const frame = useWindowFrame(createWindowFrameControls(api.window.frameRuntime))
  followWindowScrollBars(rest, frame)
  const picker = createPickerSession()
  const itemLists = createCommandItemLists({
    listLists: api.plugins.declaredCommands.listDeclaredItemLists,
    readFileKinds: api.vault.file.getFileKinds,
  })
  const base = createWindowBase({ api, foundation, picker, itemLists })
  const { tabs, tabParts, vault, windowSettings, getTarget, appCommands } = base
  const plugins = createWindowPlugins({
    foundation: { api, log, rest, frame, status, registry },
    tabs,
    vault,
    itemLists,
    windowSettings,
    getTarget,
    appCommands,
    picker,
  })
  const palettes = createWindowPalettes({
    foundation: { api, log, rest, registry, settingsRequests },
    tabs,
    vault,
    itemLists,
    windowSettings,
    getTarget,
    appCommands,
    plugins,
  })
  const startFoundation = { api, log, rest, frame, connections, settingsRequests }
  registerWindowControls({
    foundation: startFoundation,
    windowTabs: tabs.windowTabs,
    windowSettings,
    pluginHealth: vault.window.pluginHealth,
    getTarget,
    plugins,
    palettes,
  })
  const start = createWindowStart({
    foundation: startFoundation,
    tabs,
    tabParts,
    vault,
    itemLists,
    windowSettings,
    plugins,
    palettes,
  })
  return { tabs, tabParts, vault, getTarget, palettes, start }
}

/** What the component that draws the window is given. */
export type WindowParts = ReturnType<typeof createWindow>
