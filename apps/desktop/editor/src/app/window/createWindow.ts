/**
 * The window composed in four steps, each made from the ones before: the base (the tabs, the
 * vault, the commands of the features), the plugins, the palettes, and the start. Every call to the
 * core goes over the transports the window is given.
 */
import type { WindowTransports } from '@/shared/api/clients'
import { createWindowApi } from './createWindowApi'
import { createWindowBase } from './createWindowBase'
import { createWindowPalettes } from './createWindowPalettes'
import { createWindowPlugins } from './createWindowPlugins'
import { createWindowStart, registerWindowControls } from './createWindowStart'

/** Everything the window is made of, made once and handed to what draws it. */
export const createWindow = (transports: WindowTransports) => {
  const base = createWindowBase(createWindowApi(transports))
  const { foundation, tabs, tabParts, vault, windowSettings, getTarget, appCommands } = base
  const { picker } = base
  const { api, log, rest, frame, status, registry, connections, settingsRequests } = foundation
  const plugins = createWindowPlugins({
    foundation: { api, log, rest, frame, status, registry },
    tabs,
    vault,
    windowSettings,
    getTarget,
    appCommands,
    picker,
  })
  const palettes = createWindowPalettes({
    foundation: { api, log, rest, registry, settingsRequests },
    tabs,
    vault,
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
  const { views, tabMenu, bootstrap } = createWindowStart({
    foundation: startFoundation,
    tabs,
    tabParts,
    vault,
    windowSettings,
    plugins,
    palettes,
  })
  return { tabs, tabParts, vault, getTarget, palettes, views, tabMenu, bootstrap }
}

/** What the component that draws the window is given. */
export type WindowParts = ReturnType<typeof createWindow>
