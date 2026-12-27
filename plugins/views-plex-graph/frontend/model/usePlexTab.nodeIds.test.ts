/**
 * The identity of a node while the plex navigates and files move: which node stands for a note, and
 * which note a gesture on a node reaches.
 */
import { describe, expect, it } from 'vitest'
import { getRenamedPath } from '@numen/plugin-sdk'
import { createLine, createVault, settle } from '../fixtures'
import { buildTabDeps, getNode, NODE_MENU, OPEN_ROW, openTab } from '../fixtures/plexTab'
import type { NoteRelation, PathRename } from '../lib/noteGraph'
import { createPlexTab } from './usePlexTab'
import { usePlexView } from './usePlexView'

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

  const view = usePlexView({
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
    buildTabDeps(vault.editor, {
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
  const findNode = (title: string) => getNode(state, title)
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
    findNode,
    nodes,
    edges,
    moveFiles,
    moveFilesAndReload,
    goToNote,
    requested: request,
    opened: openedCalls,
    ran,
    made: vault.made,
    joined: vault.joined,
    /** The vault holds every answer back until it is released. */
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
    const root = one.findNode('Root')
    const before = one.findNode('Heat')

    await one.goToNote('Root.md')
    expect(one.findNode('Heat')).toBe('')
    await one.goToNote('Root.md', ['Heat.md', 'child'])

    expect(one.findNode('Heat')).toBe(before)
    expect(one.findNode('Root')).toBe(root)
  })

  it('calls a note that stayed away two navigations what it called it, so a node still on the screen keeps its note', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    const before = one.findNode('Heat')

    await one.goToNote('Root.md')
    await one.goToNote('Cold.md', ['Ice.md', 'child'])
    await one.goToNote('Root.md', ['Heat.md', 'child'])

    expect(one.findNode('Heat')).toBe(before)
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

  it('keeps the name of a note the plex left for one navigation, from the first picture on', async () => {
    const one = openTab('Root.md', ['Child.md', 'Other.md'])
    const other = one.findNode('Other.md')

    await one.state.canvas.view.go('Child.md')
    await settle()
    await one.state.canvas.view.go('Root.md')
    await settle()

    expect(one.findNode('Other.md')).toBe(other)
  })

  it('keeps the note of a node drawn two navigations ago', async () => {
    const plex = openTab('Root.md', ['Heat.md'])
    const heat = plex.findNode('Heat.md')

    await plex.state.canvas.view.go('Other.md')
    await settle()
    await plex.state.canvas.view.go('Another.md')
    await settle()

    expect(heat).not.toBe('')
    expect(plex.state.canvas.widgets.getPath(heat)).toBe('Heat.md')
  })
})

describe('a note whose file moved', () => {
  it('keeps what the picture calls it, so nothing is drawn again', async () => {
    const one = await inVault('Entropy.md')
    const before = one.nodes()

    await one.moveFilesAndReload({ from: 'Entropy.md', to: 'physics/Entropy.md' })

    expect(one.nodes()).toStrictEqual(before)
  })

  it('keeps it where the note that moved is one around the note in focus', async () => {
    const one = await inVault('Entropy.md', [['Heat.md', 'child']])
    const before = one.findNode('Heat')

    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    expect(one.findNode('Heat')).toBe(before)
    expect(one.view.here.value).toBe('Entropy.md')
  })

  it('keeps it where the note that moved is the one in focus', async () => {
    const one = await inVault('Entropy.md', [['Heat.md', 'child']])
    const before = one.findNode('Entropy')

    await one.moveFilesAndReload({ from: 'Entropy.md', to: 'physics/Entropy.md' })

    expect(one.findNode('Entropy')).toBe(before)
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

    one.state.nodes.activate(one.findNode('Heat'))

    expect(one.requested.at(-1)).toBe('physics/Heat.md')
  })

  it('opens the note the node remains for, called what the picture calls it', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    one.state.nodes.openNode(one.findNode('Heat'), 'split')

    expect(one.opened).toStrictEqual([['physics/Heat.md', 'Heat', 'split']])
  })

  it('runs a command on the note the menu stood on', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    one.state.menu.openMenu({ node: one.findNode('Heat'), at: { x: 1, y: 2 }, opening: 'pointer' })
    one.state.menu.chooseMenuItem(OPEN_ROW)

    expect(one.ran).toStrictEqual([['app:file.open', 'physics/Heat.md', 'Heat']])
  })

  it('makes a note in a relation of the note the node remains for', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    await one.state.nodes.addNode(one.findNode('Heat'), 'child')

    expect(one.made).toStrictEqual([['physics/Heat.md', 'child']])
  })

  it('joins the two notes a line was drawn between', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    await one.moveFilesAndReload({ from: 'Heat.md', to: 'physics/Heat.md' })

    await one.state.nodes.joinNodes(one.findNode('Heat'), one.findNode('Root'), 'jump')

    expect(one.joined).toStrictEqual([['physics/Heat.md', 'Root.md', 'jump']])
  })

  it('is release where the picture never drew that node', async () => {
    const one = await inVault('Root.md', [['Heat.md', 'child']])
    expect(one.findNode('Heat')).not.toBe('')
    const request = one.requested.length

    for (const node of ['Heat.md', 'Root.md', 'nothing']) {
      one.state.nodes.activate(node)
      one.state.nodes.openNode(node, 'current')
      one.state.menu.openMenu({ node, at: { x: 1, y: 2 }, opening: 'pointer' })
      one.state.menu.chooseMenuItem(OPEN_ROW)
      await one.state.nodes.addNode(node, 'child')
      await one.state.nodes.joinNodes(node, one.findNode('Root'), 'jump')
    }

    expect(one.requested).toHaveLength(request)
    expect(one.opened).toStrictEqual([])
    expect(one.ran).toStrictEqual([])
    expect(one.made).toStrictEqual([])
    expect(one.joined).toStrictEqual([])
  })
})
