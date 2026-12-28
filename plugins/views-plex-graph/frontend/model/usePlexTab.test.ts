/**
 * What one plex tab shows and how its parts reach one another: the picture, the names, the menu, the
 * quick link and the settings. The rules of each part are in the test of its own module.
 */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { createVault, settle, viewOn } from '../fixtures'
import {
  buildTabDeps,
  NEW_NOTE_ROW,
  OPEN_ROW,
  openTab,
  SAMPLE_ICON,
  type DepsOverrides,
} from '../fixtures/plexTab'
import { readLook } from './look'
import type { PlexView } from './plexTabState'
import { createPlexTab } from './usePlexTab'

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
    return createPlexTab(view as unknown as PlexView, buildTabDeps(createVault().editor, overrides))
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
    expect(openTab('Root.md').state.canvas.empty.value).toBe(false)
  })
})

describe('the menu of a tab', () => {
  const createMenuRequest = (node: string | null) => ({
    node,
    at: { x: 1, y: 2 },
    opening: 'pointer' as const,
  })

  it('is over the note of the node, under the title of the picture and with the type the core reports', () => {
    const one = openTab('Root.md', ['Sample.md'], { types: { 'Sample.md': 'sample' } })
    one.state.menu.openMenu(createMenuRequest(one.findNode('Sample.md')))

    one.state.menu.chooseMenuItem(OPEN_ROW)

    expect(one.menuTargets).toMatchObject([{ path: 'Sample.md', noteType: 'sample' }])
    expect(one.ran).toStrictEqual([['app:file.open', 'Sample.md', 'Sample']])
  })

  it('goes to the note a row created', async () => {
    const one = openTab('Root.md')
    one.state.menu.openMenu(createMenuRequest(null))

    one.state.menu.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.went).toStrictEqual(['Untitled note 1.md'])
  })

  it('stays on its note where creating does not activate, and goes to the created one where it has none', async () => {
    const settings = { activateCreated: false }
    const standing = openTab('Root.md', [], { settings })
    const empty = openTab('', [], { settings })

    await standing.state.menu.makeNote()
    await empty.state.menu.makeNote()

    expect(standing.went).toStrictEqual(['Root.md'])
    expect(empty.went).toStrictEqual(['Untitled note 1.md'])
  })

  it('closes the quick link and an outdated link inspector when it is dismissed', async () => {
    const one = openTab('Root.md', ['Child.md'])
    const at = { x: 10, y: 10 }
    one.state.quickLink.openQuickLink({ from: one.findNode('Root.md'), relation: 'child', at })
    await one.state.inspector.openLinkInspector(
      `${one.findNode('Root.md')} ${one.findNode('Child.md')}`,
      at,
    )
    expect(one.state.quickLink.quickLink.value).not.toBeNull()
    expect(one.state.inspector.linkInspector.value).not.toBeNull()

    one.state.menu.dismiss()

    expect(one.state.quickLink.quickLink.value).toBeNull()
    expect(one.state.inspector.linkInspector.value).toBeNull()
  })
})

describe('the icon of a node', () => {
  it('stays while its note travels out of the picture', async () => {
    const one = openTab('Root.md', ['Sample.md'], { types: { 'Sample.md': 'sample' } })
    const sample = one.findNode('Sample.md')

    await one.state.canvas.view.go('Other.md')

    expect(one.findNode('Sample.md')).toBe('')
    expect(one.state.menu.getNodeIcon(sample)).toBe(SAMPLE_ICON)
  })

  it('stays when the file of its note is moved', async () => {
    const one = openTab('Root.md', ['Sample.md'], { types: { 'Sample.md': 'sample' } })
    const sample = one.findNode('Sample.md')

    one.state.nodes.followMoves([{ from: 'Sample.md', to: 'Moved.md' }])

    expect(one.state.menu.getNodeIcon(sample)).toBe(SAMPLE_ICON)
  })
})

describe('what a note in the picture is called', () => {
  it('is the title the vault gave the focus', () => {
    expect(openTab('Root.md').state.nodes.getName('Root.md')).toBe('Root')
  })

  it('is the title of a note around it', () => {
    const { state } = openTab('Root.md', ['Other.md', 'Deep/Child.md'])
    expect(state.nodes.getName('Deep/Child.md')).toBe('Deep/Child')
  })

  it('is the file it is filed under, for a note the picture does not name', () => {
    expect(openTab('Root.md').state.nodes.getName('Deep/Elsewhere.md')).toBe('Elsewhere')
  })

  it('is the file it is filed under while the plex draws nothing', () => {
    const one = openTab('Root.md')
    one.state.canvas.view.noteGraph.value = null

    expect(one.state.nodes.getName('Deep/Elsewhere.md')).toBe('Elsewhere')
  })

  it('loses only the extension at the end of the file name', () => {
    expect(openTab('Root.md').state.nodes.getName('Deep/Readme.md copy.md')).toBe('Readme.md copy')
  })
})

describe('the picture', () => {
  it('is nothing while the window has nothing true to draw', () => {
    const plex = viewOn('Root.md')
    const state = createPlexTab(
      plex.view,
      buildTabDeps(createVault().editor, {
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

describe('what the picture draws a line to', () => {
  it('is what the window says it is dragging', () => {
    const one = openTab('Root.md')
    one.dragging.value = ['physics/Entropy.md', 'physics/Kelvin.md']

    expect(one.state.canvas.dragged.value).toStrictEqual([
      'physics/Entropy.md',
      'physics/Kelvin.md',
    ])
  })

  it('is nothing while the window is dragging none', () => {
    expect(openTab('Root.md').state.canvas.dragged.value).toStrictEqual([])
  })

  it('leaves out the note the plex relies on, and keeps the rest', () => {
    const one = openTab('Root.md')
    one.dragging.value = ['Root.md', 'Entropy.md']

    expect(one.state.canvas.dragged.value).toStrictEqual(['Entropy.md'])
  })
})

describe('the board given to the views of its slots', () => {
  it('names the board by its tab and follows the note in front of it', async () => {
    const plex = openTab('Root.md', ['Heat.md'])
    const { board } = plex.state.canvas.widgets

    await plex.state.canvas.view.go('Other.md')
    await settle()

    expect([board.key, board.here.value]).toStrictEqual(['plex:1', 'Other.md'])
  })

  it('moves the board to a note when go is called', async () => {
    const plex = openTab('Root.md', ['Heat.md'])

    plex.state.canvas.widgets.board.go('Heat.md')
    await settle()

    expect(plex.state.canvas.widgets.board.here.value).toBe('Heat.md')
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
      ...buildTabDeps(createVault(true).editor),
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
