/**
 * A plex tab on a made-up vault, in a window that records what the tab asks of it.
 */
import { ref, type Component } from 'vue'
import type { CommandTarget, JsonValue, SlotCommand, SlotItem } from '@numen/plugin-sdk'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { readLook } from '../model/look'
import type { PlexEditor } from '../model/plexDeps'
import { createPlexTab, type PlexTabDeps, type PlexTabState } from '../model/usePlexTab'
import { createVault, viewOn, type RelatedNoteInput, type Types } from './index'
import { getDefaultLook } from './settings'

/** The icon of the entries that carry one. */
export const SHARE_ICON: Component = { name: 'ShareIcon', render: () => null }

/** The icon the window draws a note of the tab kind `sample` with. */
export const SAMPLE_ICON: Component = { name: 'SampleIcon', render: () => null }

const createEntry = (command: string): SlotCommand => ({
  kind: 'command',
  key: `org.example.sample/command/${command}`,
  pluginId: 'org.example.sample',
  command,
  title: command,
  shortcut: '',
  hasItems: false,
})

/** The row of the entry that opens the note. */
export const OPEN_ROW = 'org.example.sample/command/app:file.open'

/** The row of the entry the slot holds over the canvas. */
export const NEW_NOTE_ROW = 'org.example.sample/command/app:note.create'

/** The entries of the slot over the canvas. */
export const CANVAS_MENU: readonly SlotItem[] = [createEntry('app:note.create')]

/** The entries of the slot over a node. */
export const NODE_MENU: readonly SlotItem[] = [
  { ...createEntry('app:file.open'), icon: SHARE_ICON },
  { kind: 'separator', key: 'separator/1' },
  { ...createEntry('org.example.sample:share.run'), icon: SHARE_ICON },
  { kind: 'separator', key: 'separator/2' },
  createEntry('app:file.remove'),
]

/** What a test replaces of the deps, a part at a time. */
export interface DepsOverrides {
  readonly window?: Partial<PlexTabDeps['window']>
  readonly menu?: Partial<PlexTabDeps['menu']>
  readonly look?: PlexTabDeps['look']
  readonly searchNames?: PlexTabDeps['searchNames']
}

/** The deps of a tab whose window opens, shows and runs nothing. */
export const buildTabDeps = (editor: PlexEditor, overrides: DepsOverrides = {}): PlexTabDeps => ({
  relations: { ...editor, roles: ['parent', 'child', 'jump'] },
  tabId: 'plex:1',
  look: overrides.look ?? getDefaultLook(),
  window: {
    isReady: ref(true),
    openNote: () => undefined,
    getNoteIcon: () => null,
    openingPath: ref(''),
    readOpeningPath: async () => '',
    dragged: ref([]),
    showMessage: () => undefined,
    ...overrides.window,
  },
  menu: {
    getMenuEntries: () => [],
    listItems: async () => [],
    runCommand: async () => '',
    ...overrides.menu,
  },
  ...(overrides.searchNames ? { searchNames: overrides.searchNames } : {}),
})

/** The look a plex reads from these settings. */
export const readLookOf = (settings: Record<string, JsonValue>) =>
  readLook(
    createMockPluginContext({ pluginId: 'md.numen.views.plex.graph', initialSettings: settings }),
  )

/** The node the picture of a tab draws under this title, empty where it draws none. */
export const getNode = (state: PlexTabState, title: string): string =>
  state.canvas.picture.value?.nodes.find((node) => node.title === title)?.id ?? ''

/** How the vault of a tab answers, and the settings the tab reads. */
export interface TabSetup {
  readonly takes?: boolean
  readonly types?: Types
  readonly settings?: Record<string, JsonValue>
}

/** A tab on a note, and every request it made of the vault and the window, in order. */
export const openTab = (
  targetPath: string,
  relatedNotes: readonly RelatedNoteInput[] = [],
  { takes = true, types = {}, settings = {} }: TabSetup = {},
) => {
  const plex = viewOn(targetPath, relatedNotes, types)
  const vault = createVault(takes)
  const opened: [string, string, string][] = []
  const ran: [string, string, string][] = []
  const menuTargets: CommandTarget[] = []
  const messages: string[] = []
  /** The notes the window is dragging over this picture, which a test sets. */
  const dragging = ref<readonly string[]>([])
  /** The path the window answers a run of the command that makes a note with, which a test empties. */
  const created = ref('Untitled note 1.md')
  const deps = buildTabDeps(vault.editor, {
    look: readLookOf(settings),
    window: {
      openNote: (path, options) => {
        opened.push([path, options?.title ?? '', options?.showing ?? 'current'])
      },
      getNoteIcon: (tabKind) => (tabKind === 'sample' ? SAMPLE_ICON : null),
      openingPath: ref('Opening.md'),
      readOpeningPath: async () => 'Opening.md',
      dragged: dragging,
      showMessage: (text) => messages.push(text),
    },
    menu: {
      getMenuEntries: (target) => {
        menuTargets.push(target)
        return target.isFolder ? CANVAS_MENU : NODE_MENU
      },
      runCommand: async (id, target) => {
        ran.push([id, target.path, target.title])
        return id === 'app:note.create' ? created.value : ''
      },
    },
  })
  const state = createPlexTab(plex.view, deps)
  const findNode = (path: string) => getNode(state, path.replace(/\.md$/, ''))
  return {
    state,
    findNode,
    dragging,
    created,
    went: plex.went,
    ...vault,
    opened,
    ran,
    menuTargets,
    messages,
  }
}
