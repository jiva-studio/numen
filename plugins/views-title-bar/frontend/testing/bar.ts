/** What the stories of the title bar share: the commands and the views placed in it, and where to find its title and the page. */
import { within } from 'storybook/test'
import { h, markRaw, type FunctionalComponent } from 'vue'
import { FilePlus, FolderTree, Search, Settings, Waypoints } from '@lucide/vue'
import type { AppInfo, SlotItem, VaultsState } from '@numen/plugin-sdk'
import type { VaultPosition } from '../lib/title'
import { buildCommand, buildSeparator, view } from './entries'

export interface Knobs {
  appName: string
  vaults: VaultsState
  platform: AppInfo['platform']
  buttons: 'windows' | 'mac'
  vaultPosition: VaultPosition
  isMaximized: boolean
  commands: readonly SlotItem[]
  status: readonly SlotItem[]
  onSwitchVault: (id: string) => void
  onRunCommand: (command: string) => void
  canCreateVault: boolean
  onCreateVault: () => void
  width: string
}

export const FILES = buildCommand('files', {
  title: 'Open file tree',
  icon: FolderTree,
  shortcut: 'mod+shift+e',
})
const PLEX = buildCommand('plex', {
  title: 'Open plex graph',
  icon: Waypoints,
  shortcut: 'mod+shift+x',
})
export const NEW_NOTE = buildCommand('note', { title: 'Create note', icon: FilePlus })
const SEARCH = buildCommand('search', { title: 'Search vault', icon: Search })
const SETTINGS = buildCommand('settings', { title: 'Open settings', icon: Settings })
export const THREE = [FILES, PLEX, buildSeparator(1), NEW_NOTE]
export const ALL = [FILES, PLEX, buildSeparator(1), NEW_NOTE, buildSeparator(2), SEARCH, SETTINGS]

const createChip = (text: string): FunctionalComponent =>
  markRaw(() =>
    h('span', { 'data-chip': text, style: 'padding-inline: 8px; white-space: nowrap' }, text),
  )
export const TASKS = view('tasks', createChip('2 active'))
export const STATS = view('stats', createChip('6,792 notes'))
export const UPDATE = view('update', createChip('v2026.11.2'))

export const getTitle = (canvas: HTMLElement): HTMLElement =>
  canvas.querySelector<HTMLElement>('[data-title]')!

export const getPage = (canvas: HTMLElement) => within(canvas.ownerDocument.body)
