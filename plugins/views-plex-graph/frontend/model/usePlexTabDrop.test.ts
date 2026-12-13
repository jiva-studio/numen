import { describe, expect, it } from 'vitest'
import { ref, type Component } from 'vue'
import { createPlexTab, type PlexTabState, type PlexTabDeps } from './usePlexTab'
import type { PlexEditor } from './plexDeps'
import type { CommandTarget, JsonValue, SlotCommand, SlotItem } from '@numen/plugin-sdk'
import { usePlexView as viewing } from './usePlexView'
import { WORDS as words } from '../words'
import { createLine, createVault, viewOn, type Types, type RelatedNoteInput } from '../fixtures'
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

/** The row of the entry that opens the note. */
const OPEN_ROW = 'org.example.sample/command/app:file.open'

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

describe('notes dragged in and dropped over the picture', () => {
  it('writes the link into the note the plex relies on, naming the dragged one second', async () => {
    const one = tab('Root.md', ['Child.md'])

    await one.state.nodes.dropNodes(['physics/Entropy.md'], 'child')

    expect(one.joined).toEqual([['Root.md', 'physics/Entropy.md', 'child']])
    expect(one.went).toEqual(['Root.md'])
  })

  it('writes one for each of them, to the one note in the one relation', async () => {
    const one = tab('Root.md')

    await one.state.nodes.dropNodes(['Entropy.md', 'Kelvin.md', 'Heat.md'], 'child')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'child'],
      ['Root.md', 'Kelvin.md', 'child'],
      ['Root.md', 'Heat.md', 'child'],
    ])
    expect(one.went).toEqual(['Root.md'])
  })

  it('takes the relation the drag named, whichever it was', async () => {
    const one = tab('Root.md')

    await one.state.nodes.dropNodes(['Entropy.md'], 'parent')
    await one.state.nodes.dropNodes(['Heat.md'], 'jump')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'parent'],
      ['Root.md', 'Heat.md', 'jump'],
    ])
  })

  it('writes the rest where one of them failed, and says which stayed', async () => {
    const one = tab('Root.md')
    one.notJoinedPaths.add('Kelvin.md')

    await one.state.nodes.dropNodes(['Entropy.md', 'Kelvin.md', 'Heat.md'], 'child')

    expect(one.joined).toEqual([
      ['Root.md', 'Entropy.md', 'child'],
      ['Root.md', 'Kelvin.md', 'child'],
      ['Root.md', 'Heat.md', 'child'],
    ])
    expect(one.messages).toEqual([`${words.notJoined} Kelvin`])
    expect(one.went).toEqual(['Root.md'])
  })

  it('says every one of them where the vault would write none, and travels nowhere', async () => {
    const one = tab('Root.md', [], false)

    await one.state.nodes.dropNodes(['Entropy.md', 'Heat.md'], 'child')

    expect(one.messages).toEqual([`${words.notJoined} Entropy, Heat`])
    expect(one.went).toEqual([])
  })

  it('joins nothing where the plex has nowhere to stand', async () => {
    const one = tab('')

    await one.state.nodes.dropNodes(['Entropy.md'], 'child')

    expect(one.joined).toEqual([])
    expect(one.messages).toEqual([])
  })

  it('leaves the note the plex relies on out, and joins the rest', async () => {
    const one = tab('Root.md')

    await one.state.nodes.dropNodes(['Root.md', 'Entropy.md'], 'child')

    expect(one.joined).toEqual([['Root.md', 'Entropy.md', 'child']])
    expect(one.messages).toEqual([])
  })
})

describe('what the picture draws a line to', () => {
  it('is what the window says it is dragging', () => {
    const one = tab('Root.md')
    one.dragging.value = ['physics/Entropy.md', 'physics/Kelvin.md']

    expect(one.state.canvas.dragged.value).toStrictEqual([
      'physics/Entropy.md',
      'physics/Kelvin.md',
    ])
  })

  it('is nothing while the window is dragging none', () => {
    expect(tab('Root.md').state.canvas.dragged.value).toStrictEqual([])
  })

  it('leaves out the note the plex relies on, and keeps the rest', () => {
    const one = tab('Root.md')
    one.dragging.value = ['Root.md', 'Entropy.md']

    expect(one.state.canvas.dragged.value).toStrictEqual(['Entropy.md'])
  })
})

/** A note beside another: where it is located, and the note it comes through. */
describe('a note whose file moved', () => {
  it('keeps what the picture calls it, so nothing is drawn again', async () => {
    const one = await inVault('Entropy.md')
    const before = one.nodes()

    await one.moveFilesAndReload({ from: 'Entropy.md', to: 'physics/Entropy.md' })

    expect(one.nodes()).toStrictEqual(before)
  })

  it('keeps it where the note that moved is one around the note in focus', async () => {
    const one = await inVault('Entropy.md', [['Heat.md', 'child']])
    const before = one.node('Heat')

    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    expect(one.node('Heat')).toBe(before)
    expect(one.view.here.value).toBe('Entropy.md')
  })

  it('keeps it where the note that moved is the one in focus', async () => {
    const one = await inVault('Entropy.md', [['Heat.md', 'child']])
    const before = one.node('Entropy')

    await one.moveFilesAndReload({ from: 'Entropy.md', to: 'physics/Entropy.md' })

    expect(one.node('Entropy')).toBe(before)
    expect(one.view.here.value).toBe('physics/Entropy.md')
  })

  it('keeps it for every note of a folder that moved at once', async () => {
    const one = await inVault('physics/Entropy.md', [
      ['physics/Heat.md', 'child'],
      ['physics/Cold.md', 'child'],
    ])
    const before = one.nodes()

    await one.moveFilesAndReload(
      { from: 'physics/Entropy.md', to: 'science/Entropy.md' },
      { from: 'physics/Heat.md', to: 'science/Heat.md' },
      { from: 'physics/Cold.md', to: 'science/Cold.md' },
    )

    expect(one.nodes()).toStrictEqual(before)
    expect(one.view.here.value).toBe('science/Entropy.md')
  })

  it('keeps it where two notes traded paths in one change', async () => {
    const one = await inVault('Root.md', [
      ['One.md', 'child'],
      ['Two.md', 'child'],
    ])
    const [, first, second] = one.picture()?.nodes ?? []

    await one.moveFilesAndReload({ from: 'One.md', to: 'Two.md' }, { from: 'Two.md', to: 'One.md' })

    const [, now, later] = one.picture()?.nodes ?? []
    expect(now?.id).toBe(first?.id)
    expect(later?.id).toBe(second?.id)
    expect([now?.title, later?.title]).toStrictEqual(['Two', 'One'])
  })

  it('keeps it through a second move', async () => {
    const one = await inVault('Entropy.md', [['Heat.md', 'child']])
    const before = one.nodes()

    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })
    await one.moveFilesAndReload({ from: 'physics/Heat.md', to: 'thermo/Heat.md' })

    expect(one.nodes()).toStrictEqual(before)
  })

  it('runs the same edge between the same two nodes', async () => {
    const one = await inVault('Entropy.md', [
      ['Physics.md', 'parent'],
      ['Heat.md', 'sibling', 'Physics.md'],
    ])
    const before = one.edges()
    expect(before).toHaveLength(2)

    await one.moveFilesAndReload(
      { from: 'Physics.md', to: 'science/Physics.md' },
      { from: 'Heat.md', to: 'science/Heat.md' },
    )

    expect(one.edges()).toStrictEqual(before)
  })

  it('is called something different from every other note of the picture', async () => {
    const one = await inVault('Entropy.md', [
      ['Heat.md', 'child'],
      ['Physics.md', 'parent'],
      ['Cold.md', 'sibling', 'Physics.md'],
    ])

    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    const nodeIds = one.picture()?.nodes.map((node) => node.id) ?? []
    expect(new Set(nodeIds).size).toBe(4)
  })
})

describe('a gesture the plex reports', () => {
  it('travels to the note the node remains for', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    one.state.nodes.activate(one.node('Heat'))

    expect(one.requested.at(-1)).toBe('physics/Heat.md')
  })

  it('opens the note the node remains for, called what the picture calls it', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    one.state.nodes.openNode(one.node('Heat'), 'split')

    expect(one.opened).toStrictEqual([['physics/Heat.md', 'Heat', 'split']])
  })

  it('runs a command on the note the menu stood on', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    one.state.menu.openMenu({ node: one.node('Heat'), at: { x: 1, y: 2 }, opening: 'pointer' })
    one.state.menu.chooseMenuItem(OPEN_ROW)

    expect(one.ran).toStrictEqual([['app:file.open', 'physics/Heat.md', 'Heat']])
  })

  it('makes a note in a relation of the note the node remains for', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    await one.state.nodes.addNode(one.node('Heat'), 'child')

    expect(one.made).toStrictEqual([['physics/Heat.md', 'child']])
  })

  it('joins the two notes a line was drawn between', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    await one.state.nodes.joinNodes(one.node('Heat'), one.node('Root'), 'jump')

    expect(one.joined).toStrictEqual([['physics/Heat.md', 'Root.md', 'jump']])
  })

  it('is release where the picture never drew that node', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    expect(one.node('Heat')).not.toBe('')
    const request = one.requested.length

    for (const node of ['Heat.md', 'Root.md', 'nothing']) {
      one.state.nodes.activate(node)
      one.state.nodes.openNode(node, 'current')
      one.state.menu.openMenu({ node, at: { x: 1, y: 2 }, opening: 'pointer' })
      one.state.menu.chooseMenuItem(OPEN_ROW)
      await one.state.nodes.addNode(node, 'child')
      await one.state.nodes.joinNodes(node, one.node('Root'), 'jump')
    }

    expect(one.requested).toHaveLength(request)
    expect(one.opened).toStrictEqual([])
    expect(one.ran).toStrictEqual([])
    expect(one.made).toStrictEqual([])
    expect(one.joined).toStrictEqual([])
  })
})
