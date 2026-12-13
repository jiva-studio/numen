/**
 * Gesture evaluation in a plex, without a rendered screen.
 *
 * A note created from a node other than the focus is the case under test: it
 * is written into the vault regardless, and a graph one relation deep renders
 * it only from the node it was created from.
 */
import { describe, expect, it } from 'vitest'
import { ref, type Component } from 'vue'
import { createPlexTab, type PlexTabState, type PlexTabDeps } from './usePlexTab'
import type { PlexEditor } from './plexDeps'
import type { CommandTarget, JsonValue, SlotCommand, SlotItem } from '@numen/plugin-sdk'
import { createVault, settle, viewOn, type Types, type RelatedNoteInput } from '../fixtures'
import type { PlexView } from './plexTabState'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { getDefaultLook } from '../fixtures/settings'
import { readLook } from './look'

const SHARE_ICON: Component = { name: 'ShareIcon', render: () => null }

const SAMPLE_ICON: Component = { name: 'SampleIcon', render: () => null }

const createEntry = (command: string, extra: Partial<SlotCommand> = {}): SlotCommand => ({
  kind: 'command',
  key: `org.example.sample/command/${command}`,
  pluginId: 'org.example.sample',
  command,
  title: command,
  shortcut: '',
  hasItems: false,
  ...extra,
})

/** The row of the entry that opens the note. */
const OPEN_ROW = 'org.example.sample/command/app:file.open'

/** The row of the entry the slot holds over the canvas. */
const NEW_NOTE_ROW = 'org.example.sample/command/app:note.create'

/** The entries the slot of the canvas menu holds in these tests. */
const CANVAS_MENU: readonly SlotItem[] = [createEntry('app:note.create')]

/** The entries the slot of the node menu holds in these tests. */
const NODE_MENU: readonly SlotItem[] = [
  createEntry('app:file.open', { icon: SHARE_ICON }),
  { kind: 'separator', key: 'separator/1' },
  createEntry('org.example.sample:share.run', { icon: SHARE_ICON }),
  { kind: 'separator', key: 'separator/2' },
  createEntry('app:file.remove'),
]

/** What a test replaces of the deps, a part at a time. */
interface DepsOverrides {
  readonly window?: Partial<PlexTabDeps['window']>
  readonly menu?: Partial<PlexTabDeps['menu']>
  readonly searchNames?: PlexTabDeps['searchNames']
}

const createDeps = (editor: PlexEditor, overrides: DepsOverrides = {}): PlexTabDeps => ({
  relations: { ...editor, roles: ['parent', 'child', 'jump'] },
  tabId: 'plex:1',
  look: getDefaultLook(),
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

const tab = (
  targetPath: string,
  relatedNotes: readonly RelatedNoteInput[] = [],
  takes = true,
  types: Types = {},
  settings: Record<string, JsonValue> = {},
) => {
  const plex = viewOn(targetPath, relatedNotes, types)
  const vault = createVault(takes)
  const openedCalls: [string, string, string][] = []
  const request: string[] = []
  const ran: [string, string, string][] = []
  const menuTargets: CommandTarget[] = []
  const messages: string[] = []
  /** The notes the window is dragging over this picture, which a test sets. */
  const dragging = ref<readonly string[]>([])
  /** The path the window answers a run of the command that makes a note with, which a test empties. */
  const created = ref('Untitled note 1.md')
  const deps: PlexTabDeps = {
    relations: { ...vault.editor, roles: ['parent', 'child', 'jump'] },
    tabId: 'plex:1',
    look: readLook(
      createMockPluginContext({ pluginId: 'md.numen.views.plex.graph', initialSettings: settings }),
    ),
    window: {
      isReady: ref(true),
      openNote: (path, options) => {
        openedCalls.push([path, options?.title ?? '', options?.showing ?? 'current'])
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
      listItems: async () => [],
      runCommand: async (id, target) => {
        ran.push([id, target.path, target.title])
        return id === 'app:note.create' ? created.value : ''
      },
    },
  }
  const state = createPlexTab(plex.view, deps)
  /** The label of a note in the graph, which a gesture on it carries. */
  const node = (path: string) => getNode(state, path.replace(/\.md$/, ''))
  return {
    state,
    node,
    dragging,
    created,
    went: plex.went,
    ...vault,
    opened: openedCalls,
    requested: request,
    requestLog: request,
    ran,
    menuTargets,
    messages,
  }
}

const getNode = (state: PlexTabState, title: string): string =>
  state.canvas.picture.value?.nodes.find((node) => node.title === title)?.id ?? ''

/** The icons the window draws a declared command and a note of a declared type with. */
describe('a note made from a node', () => {
  it('remains the plex on the node it was made from', async () => {
    const one = tab('Root.md', ['Child.md'])

    await one.state.nodes.addNode(one.node('Child.md'), 'child')

    expect(one.made).toEqual([['Child.md', 'child']])
    expect(one.went).toEqual(['Child.md'])
  })

  it('leaves the plex where it is when that node is the focus', async () => {
    const one = tab('Root.md')

    await one.state.nodes.addNode(one.node('Root.md'), 'child')

    expect(one.went).toEqual(['Root.md'])
    expect(one.state.canvas.view.here.value).toBe('Root.md')
  })

  it('travels nowhere when the vault made nothing', async () => {
    const one = tab('Root.md', ['Child.md'], false)

    await one.state.nodes.addNode(one.node('Child.md'), 'parent')

    expect(one.went).toEqual([])
  })
})

describe('two notes a line was drawn between', () => {
  it('remains the plex on the note the line was drawn from', async () => {
    const one = tab('Root.md', ['Child.md', 'Other.md'])

    await one.state.nodes.joinNodes(one.node('Child.md'), one.node('Other.md'), 'jump')

    expect(one.joined).toEqual([['Child.md', 'Other.md', 'jump']])
    expect(one.went).toEqual(['Child.md'])
  })

  it('travels nowhere when nothing was written', async () => {
    const one = tab('Root.md', ['Child.md'], false)

    await one.state.nodes.joinNodes(one.node('Child.md'), one.node('Root.md'), 'jump')

    expect(one.went).toEqual([])
  })
})

describe('the menu on a node', () => {
  const createMenuRequest = (node: string) => ({
    node,
    at: { x: 1, y: 2 },
    opening: 'pointer' as const,
  })

  it('passes the command the note it was requested for on, called what the picture calls it', () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))

    one.state.menu.chooseMenuItem(OPEN_ROW)

    expect(one.ran).toEqual([['app:file.open', 'Child.md', 'Child']])
    expect(one.state.menu.request.value).toBeNull()
  })

  it('draws the entries of the slot over the note of the node, and runs nothing it does not offer', () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))

    expect(one.state.menu.menuItems.value.map((item) => [item.id, item.group])).toStrictEqual([
      ['org.example.sample/command/app:file.open', '0'],
      ['org.example.sample/command/org.example.sample:share.run', '1'],
      ['org.example.sample/command/app:file.remove', '2'],
    ])
    expect(one.menuTargets).toStrictEqual([
      { path: 'Child.md', title: 'Child', isFolder: false, others: [], tab: '', noteType: 'note' },
    ])
    one.state.menu.chooseMenuItem('constructor')
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))
    one.state.menu.chooseMenuItem('org.example.sample/command/org.example.sample:share.run')

    expect(one.ran).toEqual([['org.example.sample:share.run', 'Child.md', 'Child']])
  })

  it('does not offer a new note over a node', () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))

    expect(one.state.menu.menuItems.value.map((item) => item.id)).not.toContain(NEW_NOTE_ROW)
  })

  it('passes the note type of a node that is not a plain note', () => {
    const one = tab('Root.md', ['Sample.md'], true, { 'Sample.md': 'sample' })
    one.state.menu.openMenu(createMenuRequest(one.node('Sample.md')))

    expect(one.menuTargets.at(-1)).toMatchObject({ path: 'Sample.md', noteType: 'sample' })
  })

  it('draws a row with the icon of its entry, and none without one', () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))

    expect(one.state.menu.getMenuIcon('org.example.sample/command/app:file.open')).toBe(SHARE_ICON)
    expect(one.state.menu.getMenuIcon('org.example.sample/command/app:file.remove')).toBeNull()
  })

  it('does nothing when it relies on nothing', () => {
    const one = tab('Root.md')

    one.state.menu.chooseMenuItem(OPEN_ROW)

    expect(one.ran).toEqual([])
  })

  it('goes when the picture under it does', () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.menu.openMenu(createMenuRequest(one.node('Child.md')))

    one.state.menu.dismiss()

    expect(one.state.menu.request.value).toBeNull()
  })
})

/**
 * A picture is nothing for more reasons than an empty vault, and only one of
 * them is a plex to offer a note over.
 */
describe('a plex drawing nothing', () => {
  const plex = (overrides: DepsOverrides) => {
    const view = {
      noteGraph: ref(null),
      here: ref(''),
      error: ref(''),
      go: async () => undefined,
      lifecycle: { followMoves: () => undefined, close: () => undefined },
    }
    return createPlexTab(view as unknown as PlexView, createDeps(createVault().editor, overrides))
  }

  it('is an empty vault where the vault is read and opens with no note', () => {
    expect(plex({}).canvas.empty.value).toBe(true)
  })

  it('is not an empty vault where the vault could not be opened', () => {
    expect(
      plex({
        window: {
          isReady: ref(false),
        },
      }).canvas.empty.value,
    ).toBe(false)
  })

  it('is not an empty vault while the first answer is on its way', () => {
    expect(
      plex({
        window: {
          openingPath: ref('Opening.md'),
        },
      }).canvas.empty.value,
    ).toBe(false)
  })

  it('is not an empty vault once the plex relies on a note', () => {
    expect(tab('Root.md').state.canvas.empty.value).toBe(false)
  })
})

describe('the note a plex without notes creates', () => {
  it('is made in the vault root and shown', async () => {
    const one = tab('Root.md')

    await one.state.menu.makeNote()

    expect(one.ran).toStrictEqual([['app:note.create', '', '']])
    expect(one.went).toStrictEqual(['Untitled note 1.md'])
  })

  it('shows nothing where the run made no note', async () => {
    const one = tab('Root.md')
    one.created.value = ''

    await one.state.menu.makeNote()

    expect(one.went).toStrictEqual([])
  })
})

describe('the menu of a place with no node', () => {
  const request = { node: null, at: { x: 1, y: 2 }, opening: 'pointer' as const }

  it('asks for the entries over the vault root of its own tab', () => {
    const one = tab('Root.md')

    one.state.menu.openMenu(request)

    expect(one.menuTargets).toStrictEqual([
      { path: '', title: '', isFolder: true, others: [], tab: 'plex:1' },
    ])
  })

  it('draws the entries the slot holds over the canvas', () => {
    const one = tab('Root.md')
    one.state.menu.openMenu(request)

    expect(one.state.menu.menuItems.value.map((item) => item.id)).toStrictEqual([NEW_NOTE_ROW])
  })

  it('runs the command of the row over the canvas target, and closes the menu', async () => {
    const one = tab('Root.md')
    one.state.menu.openMenu(request)

    one.state.menu.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.ran).toStrictEqual([['app:note.create', '', '']])
    expect(one.state.menu.request.value).toBeNull()
  })

  it('shows the note the run made', async () => {
    const one = tab('Root.md')
    one.state.menu.openMenu(request)

    one.state.menu.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.went).toStrictEqual(['Untitled note 1.md'])
    expect(one.state.canvas.view.here.value).toBe('Untitled note 1.md')
  })

  it('shows nothing where the run made no note', async () => {
    const one = tab('Root.md')
    one.created.value = ''
    one.state.menu.openMenu(request)

    one.state.menu.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.went).toStrictEqual([])
  })
})

describe('what a note in the picture is called', () => {
  it('is the title the vault gave the focus', () => {
    expect(tab('Root.md').state.nodes.getName('Root.md')).toBe('Root')
  })

  it('is the title of a note around it', () => {
    expect(tab('Root.md', ['Deep/Child.md']).state.nodes.getName('Deep/Child.md')).toBe(
      'Deep/Child',
    )
  })

  it('is the file it is filed under, for a note the picture does not name', () => {
    expect(tab('Root.md').state.nodes.getName('Deep/Elsewhere.md')).toBe('Elsewhere')
  })
})

describe('the picture', () => {
  it('is nothing while the window has nothing true to draw', () => {
    const plex = viewOn('Root.md')
    const state = createPlexTab(
      plex.view,
      createDeps(createVault().editor, {
        window: {
          isReady: ref(false),
          dragged: ref(['Entropy.md']),
        },
      }),
    )

    expect(state.canvas.picture.value).toBeNull()
    // Nothing is drawn, so nothing can be dragged onto it.
    expect(state.canvas.dragged.value).toStrictEqual([])
  })
})

describe('a node of an earlier picture that is still on the screen', () => {
  it('answers the note it was drawn for after the plex has moved on twice', async () => {
    const plex = tab('Root.md', ['Heat.md'])
    const heat = plex.node('Heat.md')

    await plex.state.canvas.view.go('Other.md')
    await settle()
    await plex.state.canvas.view.go('Another.md')
    await settle()

    expect(heat).not.toBe('')
    expect(plex.state.canvas.widgets.getPath(heat)).toBe('Heat.md')
  })
})

describe('the board given to the views of its slots', () => {
  it('names the board by its tab and follows the note in front of it', async () => {
    const plex = tab('Root.md', ['Heat.md'])
    const { board } = plex.state.canvas.widgets

    await plex.state.canvas.view.go('Other.md')
    await settle()

    expect([board.key, board.here.value]).toStrictEqual(['plex:1', 'Other.md'])
  })

  it('moves the board to a note when go is called', async () => {
    const plex = tab('Root.md', ['Heat.md'])

    plex.state.canvas.widgets.board.go('Heat.md')
    await settle()

    expect(plex.state.canvas.widgets.board.here.value).toBe('Heat.md')
  })
})
