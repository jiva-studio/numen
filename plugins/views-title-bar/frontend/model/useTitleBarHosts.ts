/**
 * What the bar draws, read from the host services: the entries of its two slots, the ids of
 * the commands the window runs, the vaults of the window and the state of the window, each followed
 * until the bar is removed. A window that offers none of them gives empty slots, no commands, no
 * vaults and a window that is not maximized.
 */
import { onScopeDispose, shallowRef } from 'vue'
import {
  SLOT,
  type CommandsHost,
  type Disposable,
  type SlotHost,
  type SlotItem,
  type VaultsHost,
  type VaultsState,
  type WindowHost,
  type WindowState,
} from '@numen/plugin-sdk'

const NO_VAULTS: VaultsState = { vaults: [], current: null }
const RESTORED: WindowState = { isMaximized: false, isFullscreen: false }

/** The host services the bar follows; a window that offers none of commands, vaults and window state leaves it out. */
export interface TitleBarHosts {
  readonly slots: Pick<SlotHost, 'watchEntries'>
  readonly commands?: Pick<CommandsHost, 'watch'> | undefined
  readonly vaults?: Pick<VaultsHost, 'watch'> | undefined
  readonly window?: Pick<WindowHost, 'watch'> | undefined
}

export function useTitleBarHosts(host: TitleBarHosts) {
  const commands = shallowRef<readonly SlotItem[]>([])
  const status = shallowRef<readonly SlotItem[]>([])
  const vaults = shallowRef<VaultsState>(NO_VAULTS)
  const window = shallowRef<WindowState>(RESTORED)
  const commandIds = shallowRef<readonly string[]>([])

  const watches: Disposable[] = []
  const { slots } = host
  watches.push(slots.watchEntries(SLOT.titleBarCommands, (next) => (commands.value = next)))
  watches.push(slots.watchEntries(SLOT.titleBarStatus, (next) => (status.value = next)))
  if (host.commands) watches.push(host.commands.watch((next) => (commandIds.value = next)))
  if (host.vaults) watches.push(host.vaults.watch((next) => (vaults.value = next)))
  if (host.window) watches.push(host.window.watch((next) => (window.value = next)))
  onScopeDispose(() => {
    for (const one of watches.splice(0)) one.dispose()
  })

  return { commands, status, vaults, window, commandIds }
}
