import { describe, expect, it, vi } from 'vitest'
import { ref, type Component } from 'vue'
import { createPlexTab, type PlexTabState, type PlexTabDeps } from './usePlexTab'
import type { PlexEditor } from './plexDeps'
import type { CommandTarget, JsonValue, SlotCommand, SlotItem } from '@numen/plugin-sdk'
import { usePlexView as viewing } from './usePlexView'
import {
  createLine,
  createVault,
  settle,
  viewOn,
  type Types,
  type RelatedNoteInput,
} from '../fixtures'
import type { NoteRelation, PathRename } from '../lib/noteGraph'
import { getRenamedPath } from '@numen/plugin-sdk'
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

type RelatedNoteRow = readonly [path: string, relation: NoteRelation, through?: string]

const getNoteTitle = (path: string) => (path.split('/').pop() ?? path).replace(/\.md$/, '')

const inVault = async (focus: string, initialRelatedNotes: readonly RelatedNoteRow[] = []) => {
  let relatedItems = initialRelatedNotes.map(([path, relation, through]) => ({
    path,
    relation,
    through: through ?? '',
  }))
  /** An answer the vault is holding back, and what releases it. */
  let pendingGate: Promise<void> | null = null
  let release: () => void = () => undefined
  /** Every note the vault was queried about, in query order. */
  const request: string[] = []
  const vault = createVault()
  const openedCalls: [string, string, string][] = []
  const ran: [string, string, string][] = []

  const view = viewing({
    listRelatedNotes: async ([path = '']) => {
      request.push(path)
      if (pendingGate) await pendingGate
      return [
        {
          focus: { path, title: getNoteTitle(path) },
          focusType: 'note' as const,
          related: relatedItems.map((one) => ({
            path: one.path,
            title: getNoteTitle(one.path),
            type: 'note' as const,
            relation: one.relation,
          })),
          noteConnections: relatedItems.map((one) => createLine(path, one)),
        },
      ]
    },
  })
  const state = createPlexTab(
    view,
    createDeps(vault.editor, {
      window: {
        openNote: (path, options) =>
          openedCalls.push([path, options?.title ?? '', options?.showing ?? 'current']),
      },
      menu: {
        getMenuEntries: () => NODE_MENU,
        runCommand: async (id, target) => {
          ran.push([id, target.path, target.title])
          return ''
        },
      },
    }),
  )
  await view.go(focus)

  /** The current graph, which a rendered window reads. */
  const picture = () => state.canvas.picture.value
  /** The label of the note shown by this title. */
  const node = (title: string) => getNode(state, title)
  const nodes = () => (picture()?.nodes ?? []).map((one) => `${one.relation} ${one.id}`)
  /** Every edge of the graph, as the pair of nodes it connects. */
  const edges = () => (picture()?.edges ?? []).map((one) => `${one.from} -> ${one.to}`)

  /** Files moved in the vault, and the plex notified of the old and new paths. */
  const moveFiles = (...renamed: readonly PathRename[]) => {
    relatedItems = relatedItems.map((one) => ({
      ...one,
      path: getRenamedPath(renamed, one.path) || one.path,
      through: getRenamedPath(renamed, one.through) || one.through,
    }))
    state.nodes.followMoves(renamed)
  }
  /** A move, followed by a new graph request. */
  const moveFilesAndReload = async (...renamed: readonly PathRename[]) => {
    moveFiles(...renamed)
    await view.go(view.here.value)
  }
  /** The user navigates to another note, which is a graph of its own. */
  const goToNote = async (path: string, ...now: readonly RelatedNoteRow[]) => {
    relatedItems = now.map(([at, relation, through]) => ({
      path: at,
      relation,
      through: through ?? '',
    }))
    await view.go(path)
  }

  return {
    state,
    view,
    picture,
    node,
    nodes,
    edges,
    moveFiles,
    moveFilesAndReload,
    goToNote,
    requested: request,
    requestLog: request,
    opened: openedCalls,
    ran,
    made: vault.made,
    joined: vault.joined,
    /** The vault holds every answer back until it is release. */
    holdAnswers: () => {
      pendingGate = new Promise<void>((resolve) => (release = resolve))
    },
    answers: () => release(),
  }
}

describe('a plex that travelled', () => {
  it('calls the notes it arrives at nothing it called the ones it left', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    const initialNodeIds = one.picture()?.nodes.map((node) => node.id) ?? []

    await one.goToNote('Cold.md', ['Ice.md', 'child'])

    const nextNodeIds = one.picture()?.nodes.map((node) => node.id) ?? []
    expect(nextNodeIds).toHaveLength(2)
    expect(nextNodeIds.filter((id) => initialNodeIds.includes(id))).toStrictEqual([])
  })

  it('calls a note that arrives back the navigation right after leaving what it always called it', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    const root = one.node('Root')
    const before = one.node('Heat')

    await one.goToNote('Root.md')
    expect(one.node('Heat')).toBe('')
    await one.goToNote('Root.md', ['Heat.md', 'child'])

    expect(one.node('Heat')).toBe(before)
    expect(one.node('Root')).toBe(root)
  })

  it('calls a note that stayed away two navigations what it called it, so a node still on the screen keeps its note', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    const before = one.node('Heat')

    await one.goToNote('Root.md')
    await one.goToNote('Cold.md', ['Ice.md', 'child'])
    await one.goToNote('Root.md', ['Heat.md', 'child'])

    expect(one.node('Heat')).toBe(before)
  })

  it('does not cross a note that moved with an answer already on its way', async () => {
    const one = await inVault('One.md', [['Heat.md', 'child']])
    const before = one.nodes()

    // The vault is queried for the note at its old path, and the file moves while
    // that query is pending.
    one.holdAnswers()
    const nav = one.view.go('One.md')
    one.moveFiles({ from: 'One.md', to: 'moved/One.md' }, { from: 'Heat.md', to: 'moved/Heat.md' })
    one.answers()
    await nav
    one.picture()

    await one.view.go(one.view.here.value)

    expect(one.nodes()).toStrictEqual(before)
    expect(one.view.here.value).toBe('moved/One.md')
  })
})

describe('what a node remains for', () => {
  it('is what the vault says of the note the node draws', () => {
    const one = tab('Root.md', ['Sample.md', 'Form.md'], true, {
      'Sample.md': 'sample',
      'Form.md': 'form',
    })

    const getTarget = (path: string) => {
      one.state.menu.openMenu({ node: one.node(path), at: { x: 1, y: 2 }, opening: 'pointer' })
      return one.menuTargets.at(-1)
    }

    expect(getTarget('Sample.md')?.noteType).toBe('sample')
    expect(getTarget('Form.md')?.noteType).toBe('form')
    expect(getTarget('Root.md')?.noteType).toBe('note')
  })

  it('is drawn with the icon of the tab kind the core chose for it, and a note it reports none for with none', () => {
    const one = tab('Root.md', ['Sample.md'], true, { 'Sample.md': 'sample' })

    expect(one.state.menu.getNodeIcon(one.node('Sample.md'))).toBe(SAMPLE_ICON)
    expect(one.state.menu.getNodeIcon(one.node('Root.md'))).toBeNull()
  })
})

describe('a node that leaves the picture', () => {
  it('keeps the icon of its tab kind while it travels to the new centre', async () => {
    const one = tab('Root.md', ['Sample.md'], true, { 'Sample.md': 'sample' })
    const sample = one.node('Sample.md')

    await one.state.canvas.view.go('Other.md')

    expect(one.state.canvas.picture.value?.nodes.map((node) => node.title)).not.toContain('Sample')
    expect(one.state.menu.getNodeIcon(sample)).toBe(SAMPLE_ICON)
  })

  it('keeps the note type its menu passes on', async () => {
    const one = tab('Root.md', ['Sample.md'], true, { 'Sample.md': 'sample' })
    const sample = one.node('Sample.md')

    await one.state.canvas.view.go('Other.md')
    one.state.menu.openMenu({ node: sample, at: { x: 1, y: 2 }, opening: 'pointer' })

    expect(one.menuTargets.at(-1)).toMatchObject({ path: 'Sample.md', noteType: 'sample' })
  })

  it('keeps the icon of a note whose file was moved while it was away', async () => {
    const one = tab('Root.md', ['Sample.md'], true, { 'Sample.md': 'sample' })
    const sample = one.node('Sample.md')
    await one.state.canvas.view.go('Other.md')

    one.state.nodes.followMoves([{ from: 'Sample.md', to: 'Moved.md' }])

    expect(one.state.menu.getNodeIcon(sample)).toBe(SAMPLE_ICON)
  })
})

describe('quick-link popover from a node handle', () => {
  it('opens quick link request with drop coordinates', async () => {
    const one = tab('Root.md', ['Child.md'])
    const childNode = one.node('Child.md')

    await one.state.nodes.addNode(childNode, 'child', { x: 450, y: 320 })

    expect(one.state.quickLink.quickLink.value).toStrictEqual({
      from: childNode,
      relation: 'child',
      at: { x: 450, y: 320 },
    })
  })

  it('dismisses quick link popover cleanly on dismiss', async () => {
    const one = tab('Root.md')
    one.state.quickLink.openQuickLink({
      from: one.node('Root.md'),
      relation: 'parent',
      at: { x: 100, y: 200 },
    })

    one.state.quickLink.dismissQuickLink()

    expect(one.state.quickLink.quickLink.value).toBeNull()
  })

  it('creates a note and activates it by default', async () => {
    const one = tab('Root.md')
    const rootNode = one.node('Root.md')
    one.state.quickLink.openQuickLink({ from: rootNode, relation: 'child', at: { x: 100, y: 200 } })

    await one.state.quickLink.confirmQuickLink('SubTopic', false)

    expect(one.state.quickLink.quickLink.value).toBeNull()
    expect(one.made).toEqual([['Root.md', 'child']])
    expect(one.went).toEqual(['SubTopic.md'])
  })

  it('joins a note and activates it when linking activates', async () => {
    const one = tab('Root.md', ['Other.md'], true, {}, { activateLinked: true })
    const rootNode = one.node('Root.md')
    one.state.quickLink.openQuickLink({ from: rootNode, relation: 'jump', at: { x: 100, y: 200 } })

    await one.state.quickLink.confirmQuickLink('Other.md', true)

    expect(one.state.quickLink.quickLink.value).toBeNull()
    expect(one.joined).toEqual([['Root.md', 'Other.md', 'jump']])
    expect(one.went).toEqual(['Other.md'])
  })

  it('creates a note and stays when creation does not activate', async () => {
    const one = tab('Root.md', [], true, {}, { activateCreated: false })
    const rootNode = one.node('Root.md')
    one.state.quickLink.openQuickLink({ from: rootNode, relation: 'child', at: { x: 100, y: 200 } })

    await one.state.quickLink.confirmQuickLink('SubTopic', false)

    expect(one.made).toEqual([['Root.md', 'child']])
    expect(one.went).toEqual(['Root.md'])
  })

  it('joins a note and stays by default', async () => {
    const one = tab('Root.md', ['Other.md'])
    const rootNode = one.node('Root.md')
    one.state.quickLink.openQuickLink({ from: rootNode, relation: 'jump', at: { x: 100, y: 200 } })

    await one.state.quickLink.confirmQuickLink('Other.md', true)

    expect(one.joined).toEqual([['Root.md', 'Other.md', 'jump']])
    expect(one.went).toEqual(['Root.md'])
  })

  it('ignores confirmQuickLink when title is empty or quick link is inactive', async () => {
    const one = tab('Root.md')
    await one.state.quickLink.confirmQuickLink('', false)
    expect(one.made).toEqual([])

    const rootNode = one.node('Root.md')
    one.state.quickLink.openQuickLink({ from: rootNode, relation: 'child', at: { x: 100, y: 200 } })
    await one.state.quickLink.confirmQuickLink('   ', false)
    expect(one.made).toEqual([])
  })

  it('searches notes via searchNames dependency', async () => {
    const searchMock = vi.fn().mockResolvedValue([{ path: 'Note.md', title: 'Note' }])
    const plex = viewOn('Root.md', [])
    const vault = createVault()
    const stateWithSearch = createPlexTab(
      plex.view,
      createDeps(vault.editor, {
        window: {
          openingPath: ref('Opening.md'),
          readOpeningPath: async () => 'Opening.md',
        },
        searchNames: searchMock,
      }),
    )

    const results = await stateWithSearch.quickLink.searchNotes('test')
    expect(searchMock).toHaveBeenCalledWith('test')
    expect(results).toEqual([{ path: 'Note.md', title: 'Note' }])

    const stateNoSearch = createPlexTab(
      plex.view,
      createDeps(vault.editor, {
        window: {
          openingPath: ref('Opening.md'),
          readOpeningPath: async () => 'Opening.md',
        },
      }),
    )
    expect(await stateNoSearch.quickLink.searchNotes('test')).toEqual([])
  })

  it('handles openLinkInspector with invalid pair formats gracefully', async () => {
    const { state } = tab('Focus.md', ['Child.md'])
    await settle()

    await state.inspector.openLinkInspector('invalidSingleToken', { x: 0, y: 0 })
    expect(state.inspector.linkInspector.value).toBeNull()

    await state.inspector.openLinkInspector('unknown1 unknown2', { x: 0, y: 0 })
    expect(state.inspector.linkInspector.value).toBeNull()
  })

  it('searches notes via searchNotes method', async () => {
    const { state } = tab('Focus.md', ['Child.md'])
    const emptyResults = await state.quickLink.searchNotes('query')
    expect(emptyResults).toEqual([])
  })

  it('confirms quick link with whitespace title or inactive state without error', async () => {
    const { state } = tab('Focus.md', ['Child.md'])
    await state.quickLink.confirmQuickLink('  ', false)
    expect(state.quickLink.quickLink.value).toBeNull()
  })
})

describe('createPlexTab edge cases and helpers', () => {
  it('covers dismissals and menu choices', async () => {
    const one = tab('Root.md', ['Child.md'])
    one.state.quickLink.openQuickLink({
      from: one.node('Root.md'),
      relation: 'child',
      at: { x: 10, y: 10 },
    })
    expect(one.state.quickLink.quickLink.value).not.toBeNull()
    const pair = `${one.node('Root.md')} ${one.node('Child.md')}`
    await one.state.inspector.openLinkInspector(pair, { x: 10, y: 10 })
    expect(one.state.inspector.linkInspector.value).not.toBeNull()

    one.state.menu.openMenu({ node: null, at: { x: 10, y: 10 }, opening: 'pointer' })
    one.state.menu.dismiss()
    expect(one.state.menu.request.value).toBeNull()
    expect(one.state.quickLink.quickLink.value).toBeNull()
    expect(one.state.inspector.linkInspector.value).toBeNull()

    one.state.menu.openMenu({ node: null, at: { x: 10, y: 10 }, opening: 'pointer' })
    one.state.menu.chooseMenuItem('other-id')
    expect(one.state.menu.request.value).toBeNull()

    expect(one.state.canvas.empty.value).toBe(false)
    expect(one.state.canvas.dragged.value).toEqual([])
  })
})

describe('what a plex keeps calling a note', () => {
  it('keeps the name of a note the plex left for one navigation, from the first picture on', async () => {
    const one = tab('Root.md', ['Child.md', 'Other.md'])
    const other = one.node('Other.md')

    await one.state.canvas.view.go('Child.md')
    await settle()
    await one.state.canvas.view.go('Root.md')
    await settle()

    expect(one.node('Other.md')).toBe(other)
  })
})

describe('a quick link confirmed', () => {
  it('writes nothing from a node the picture never drew', async () => {
    const one = tab('Root.md', ['Other.md'])
    one.state.quickLink.openQuickLink({ from: 'nowhere', relation: 'jump', at: { x: 1, y: 2 } })

    await one.state.quickLink.confirmQuickLink('Other.md', true)

    expect(one.joined).toStrictEqual([])
    expect(one.went).toStrictEqual([])
  })

  it('remains where it stood when the vault wrote no link to the note', async () => {
    const one = tab('Root.md', ['Other.md'], false)
    one.state.quickLink.openQuickLink({
      from: one.node('Root.md'),
      relation: 'jump',
      at: { x: 1, y: 2 },
    })

    await one.state.quickLink.confirmQuickLink('Other.md', true)

    expect(one.joined).toStrictEqual([['Root.md', 'Other.md', 'jump']])
    expect(one.went).toStrictEqual([])
  })

  it('remains where it stood when the vault made no note', async () => {
    const one = tab('Root.md', [], false)
    one.state.quickLink.openQuickLink({
      from: one.node('Root.md'),
      relation: 'child',
      at: { x: 1, y: 2 },
    })

    await one.state.quickLink.confirmQuickLink('Compost', false)

    expect(one.made).toStrictEqual([['Root.md', 'child']])
    expect(one.went).toStrictEqual([])
  })
})

describe('what a note is called where the picture names it nowhere', () => {
  it('is the file it is filed under while the plex draws nothing', () => {
    const one = tab('Root.md')
    one.state.canvas.view.noteGraph.value = null

    expect(one.state.nodes.getName('Deep/Elsewhere.md')).toBe('Elsewhere')
  })

  it('is the file it is filed under alongside the notes the picture does name', () => {
    expect(tab('Root.md', ['Child.md']).state.nodes.getName('Deep/Elsewhere.md')).toBe('Elsewhere')
  })

  it('loses only the extension at the end of the file name', () => {
    expect(tab('Root.md').state.nodes.getName('Deep/Readme.md copy.md')).toBe('Readme.md copy')
  })
})

describe('what a node the picture never drew remains for', () => {
  it('is a note', () => {
    const one = tab('Root.md', [], true, { 'Root.md': 'sample' })

    one.state.menu.openMenu({ node: 'nowhere', at: { x: 1, y: 2 }, opening: 'pointer' })

    expect(one.menuTargets.at(-1)?.noteType).toBeUndefined()
  })
})

describe('a node opened', () => {
  it('opens its note here unless told where', () => {
    const one = tab('Root.md', ['Child.md'])

    one.state.nodes.openNode(one.node('Child.md'))

    expect(one.opened).toStrictEqual([['Child.md', 'Child', 'current']])
  })
})

describe('the References setting on an open tab', () => {
  const open = (initial?: string) => {
    const context = createMockPluginContext({
      pluginId: 'md.numen.views.plex.graph',
      initialSettings: initial ? { references: initial } : {},
    })
    const plex = viewOn('Root.md', [
      'Child.md',
      { path: 'Cites.md', relation: 'reference', direction: 'outgoing' },
      { path: 'CitedBy.md', relation: 'reference', direction: 'incoming' },
    ])
    const state = createPlexTab(plex.view, {
      ...createDeps(createVault(true).editor),
      look: readLook(context),
    })
    const titles = () => state.canvas.picture.value?.nodes.map((node) => node.title)
    return { context, plex, titles }
  }

  it('shows the references of both directions by default', () => {
    expect(open().titles()).toEqual(['Root', 'Child', 'Cites', 'CitedBy'])
  })

  it('loses the references when the setting is turned off, without asking the vault again', () => {
    const one = open()

    one.context.setSetting('references', 'off')

    expect(one.titles()).toEqual(['Root', 'Child'])
    expect(one.plex.went).toEqual([])
  })

  it('follows the setting from one direction to the other and back', () => {
    const one = open('outgoing')
    expect(one.titles()).toEqual(['Root', 'Child', 'Cites'])

    one.context.setSetting('references', 'incoming')
    expect(one.titles()).toEqual(['Root', 'Child', 'CitedBy'])

    one.context.setSetting('references', 'both')
    expect(one.titles()).toEqual(['Root', 'Child', 'Cites', 'CitedBy'])
  })
})

describe('the settings of what a plex activates', () => {
  const openQuickLink = (one: ReturnType<typeof tab>) =>
    one.state.quickLink.openQuickLink({
      from: one.node('Root.md'),
      relation: 'child',
      at: { x: 1, y: 2 },
    })

  const confirm = async (
    settings: Record<string, JsonValue>,
    title: string,
    isExisting: boolean,
  ) => {
    const one = tab('Root.md', ['Other.md'], true, {}, settings)
    openQuickLink(one)
    await one.state.quickLink.confirmQuickLink(title, isExisting)
    return one.went
  }

  it('lets a created note stay while linking still activates', async () => {
    const settings = { activateCreated: false, activateLinked: true }

    expect(await confirm(settings, 'Fresh', false)).toStrictEqual(['Root.md'])
    expect(await confirm(settings, 'Other.md', true)).toStrictEqual(['Other.md'])
  })

  it('lets a linked note stay while creating still activates', async () => {
    expect(await confirm({}, 'Fresh', false)).toStrictEqual(['Fresh.md'])
    expect(await confirm({}, 'Other.md', true)).toStrictEqual(['Root.md'])
  })

  it('activates the note a drag linked to only when linking activates', async () => {
    const off = tab('Root.md', ['Other.md'])
    const on = tab('Root.md', ['Other.md'], true, {}, { activateLinked: true })

    await off.state.nodes.joinNodes(off.node('Root.md'), off.node('Other.md'), 'jump')
    await on.state.nodes.joinNodes(on.node('Root.md'), on.node('Other.md'), 'jump')

    expect(off.went).toStrictEqual(['Root.md'])
    expect(on.went).toStrictEqual(['Other.md'])
  })

  it('keeps the plex on its note when the menu creates one and creating does not activate', async () => {
    const one = tab('Root.md', [], true, {}, { activateCreated: false })
    one.state.menu.openMenu({ node: null, at: { x: 1, y: 2 }, opening: 'pointer' })
    one.state.menu.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.went).toStrictEqual(['Root.md'])
  })
})
