/** What the stories of the files tab share: invented vaults, the row menus plugins add to and the tab over them. */
import { userEvent, within } from 'storybook/test'
import type { Component } from 'vue'
import { getPointerPosition } from '@numen/ui/testing'
import type { CommandItem, SlotCommand, SlotItem } from '@numen/plugin-sdk'
import { useFilesTab, type FilesTabState } from '../model/useFilesTab'
import { createFileTree, ROOT } from '../model/useFileTree'
import type { Entry } from '../types'
import { NEW_MENU, OPEN, renderDeps, ROW_MENU, TRASH } from './host'

export const buildFile = (path: string, overrides: Partial<Entry> = {}): Entry => ({
  path,
  name: path.split('/').pop() ?? path,
  isFolder: false,
  isNote: true,
  type: 'note',
  ...overrides,
})

export const buildFolder = (path: string): Entry =>
  buildFile(path, { isFolder: true, isNote: false })

/** A vault of one folder, a note, a book and a picture. */
const VAULT: Record<string, readonly Entry[]> = {
  [ROOT]: [
    buildFolder('physics'),
    buildFile('Entropy.md'),
    buildFile('Boltzmann 1877.pdf', { isNote: false }),
    buildFile('Cover.png', { isNote: false }),
  ],
  physics: [buildFile('physics/Kelvin.md')],
}

/** What a vault and the plugins of a window give a files tab. */
export interface Room {
  readonly vault: Record<string, readonly Entry[]>
  readonly entries: readonly SlotItem[]
  readonly items: Readonly<Record<string, readonly CommandItem[]>>
  readonly getEntryIcon?: (entry: Entry | null, isOpen: boolean) => Component
}

export const PLAIN: Room = { vault: VAULT, entries: ROW_MENU, items: {} }

export const createFilesTab = (open: readonly string[], room: Room): FilesTabState => {
  const list = createFileTree({ list: async (folderPath: string) => room.vault[folderPath] ?? [] })
  const state: FilesTabState = useFilesTab(list, {
    window: {
      ...renderDeps,
      ...(room.getEntryIcon ? { getEntryIcon: room.getEntryIcon } : {}),
      openEntry: () => undefined,
      setDraggedPaths: () => undefined,
      showError: () => undefined,
    },
    menu: {
      listItems: async (command) => room.items[command] ?? [],
      getMenuEntries: () => room.entries,
      runCommand: async () => '',
    },
    transfer: {
      movePath: async () => undefined,
      canDropData: () => false,
      dropData: async () => [],
    },
  })

  const openFolders = async () => {
    await list.folders.openFolder(ROOT)
    for (const folderPath of open) await list.folders.openFolder(folderPath)
  }
  openFolders().catch(state.reportFailure)

  return state
}

export const getRows = (canvas: HTMLElement) => [
  ...canvas.querySelectorAll<HTMLElement>('[role="treeitem"]'),
]

const createCommand = (pluginId: string, id: string, title: string): SlotCommand => ({
  kind: 'command',
  key: `${pluginId}/command/${id}`,
  pluginId,
  command: `${pluginId}:${id}`,
  title,
  shortcut: '',
  hasItems: true,
})

export const FROM_TEMPLATE = createCommand(
  'md.numen.tools.templates',
  'note.createFromTemplate',
  'New note from template',
)

/** A vault with a folder of templates, and the New menu the Templates plugin adds to. */
export const TEMPLATES: Room = {
  vault: {
    [ROOT]: [buildFolder('Garden'), buildFolder('Templates'), buildFile('Inbox.md')],
    Garden: [buildFile('Garden/Beds.md'), buildFile('Garden/Greenhouse.md')],
  },
  entries: [
    { ...NEW_MENU, entries: [...NEW_MENU.entries, FROM_TEMPLATE] },
    { kind: 'separator', key: 'separator/1' },
    TRASH,
  ],
  items: {
    [FROM_TEMPLATE.command]: [
      { id: 'Templates/Daily.md', title: 'Daily' },
      { id: 'Templates/Planting plan.md', title: 'Planting plan' },
      { id: 'Templates/Seed order.md', title: 'Seed order' },
    ],
  },
}

export const getMenuItem = (name: string) => within(document.body).findByRole('menuitem', { name })

export const openMenuOn = async (row: HTMLElement) => {
  const corner = getPointerPosition(row, 0, 1)
  await userEvent.pointer({
    target: row,
    coords: { clientX: corner.clientX + 160, clientY: corner.clientY },
    keys: '[MouseRight]',
  })
}

const DOWNLOAD = createCommand(
  'md.numen.tools.media.importer',
  'link.downloadMedia',
  'Download media',
)

/** A vault with a link note, and the row menu the Media Importer plugin adds to. */
export const LINKS: Room = {
  vault: {
    [ROOT]: [
      buildFolder('Talks'),
      buildFile('Soil and compost.md', { type: 'link' }),
      buildFile('Inbox.md'),
    ],
  },
  entries: [
    OPEN,
    { kind: 'separator', key: 'separator/1' },
    DOWNLOAD,
    { kind: 'separator', key: 'separator/2' },
    TRASH,
  ],
  items: {
    [DOWNLOAD.command]: [
      { id: 'video', title: 'Video' },
      { id: 'audio', title: 'Audio only' },
    ],
  },
}
