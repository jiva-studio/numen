/**
 * What the menu of a plex is over, the rows it draws, and what a chosen row runs.
 */
import { describe, expect, it } from 'vitest'
import type { Component } from 'vue'
import { NOTE_TYPE, type CommandTarget } from '@numen/plugin-sdk'
import { createVault, settle } from '../fixtures'
import {
  CANVAS_MENU,
  createDeps,
  NEW_NOTE_ROW,
  NODE_MENU,
  OPEN_ROW,
  SAMPLE_ICON,
  SHARE_ICON,
} from '../fixtures/plexTab'
import { createNodeIdMap } from '../lib/nodeIdMap'
import { usePlexMenu } from './usePlexMenu'

const REMOVE_ROW = 'org.example.sample/command/app:file.remove'

/** The command the window runs for `app:note.create` makes the note at `madePath`, or none where it is empty. */
const setUp = ({
  madePath = 'Untitled.md',
  isFailing = false,
}: { madePath?: string; isFailing?: boolean } = {}) => {
  const map = createNodeIdMap()
  const ran: [string, CommandTarget][] = []
  const targets: CommandTarget[] = []
  const shown: string[] = []
  const messages: string[] = []
  const dismissed: string[] = []
  const sample = map.getNodeId('Sample.md')
  const menu = usePlexMenu({
    map,
    tabDeps: createDeps(createVault().editor, {
      window: {
        getNoteIcon: (tabKind): Component | null => (tabKind === 'sample' ? SAMPLE_ICON : null),
        showMessage: (text) => messages.push(text),
      },
      menu: {
        getMenuEntries: (target) => {
          targets.push(target)
          return target.isFolder ? CANVAS_MENU : NODE_MENU
        },
        runCommand: async (id, target) => {
          if (isFailing) throw new Error('the vault is closed')
          ran.push([id, target])
          return madePath
        },
      },
    }),
    getName: (path) => `the title of ${path}`,
    getType: (node) => (node === sample ? 'sample' : NOTE_TYPE),
    getTabKind: (node) => (node === sample ? 'sample' : undefined),
    showCreated: async (path) => {
      shown.push(path)
    },
    dismissOthers: () => dismissed.push('others'),
  })
  const openOver = (node: string | null) =>
    menu.openMenu({ node, at: { x: 1, y: 2 }, opening: 'pointer' })
  return { ...menu, openOver, map, sample, ran, targets, shown, messages, dismissed }
}

const NOTE_TARGET: CommandTarget = {
  path: 'Child.md',
  title: 'the title of Child.md',
  isFolder: false,
  others: [],
  tab: '',
  noteType: NOTE_TYPE,
}

/** The vault root, over the tab of the plex. */
const CANVAS_TARGET: CommandTarget = {
  path: '',
  title: '',
  isFolder: true,
  others: [],
  tab: 'plex:1',
}

describe('the menu over a node', () => {
  it('draws the entries of the slot over the note of the node', () => {
    const one = setUp()

    one.openOver(one.map.getNodeId('Child.md'))

    expect(one.targets).toStrictEqual([NOTE_TARGET])
    expect(one.menuItems.value.map((item) => [item.id, item.group])).toStrictEqual([
      [OPEN_ROW, '0'],
      ['org.example.sample/command/org.example.sample:share.run', '1'],
      [REMOVE_ROW, '2'],
    ])
  })

  it('passes the type of a note that is not a plain one', () => {
    const one = setUp()

    one.openOver(one.sample)

    expect(one.targets).toMatchObject([{ path: 'Sample.md', noteType: 'sample' }])
  })

  it('does not open over a node the picture never drew', () => {
    const one = setUp()

    one.openOver('nowhere')

    expect(one.request.value).toBeNull()
    expect(one.targets).toStrictEqual([])
  })

  it('closes where the next one is asked for over a node the picture never drew', () => {
    const one = setUp()
    one.openOver(one.map.getNodeId('Child.md'))

    one.openOver('nowhere')

    expect(one.request.value).toBeNull()
  })

  it('draws a row with the icon of its entry, and none without one', () => {
    const one = setUp()
    one.openOver(one.map.getNodeId('Child.md'))

    expect(one.getMenuIcon(OPEN_ROW)).toBe(SHARE_ICON)
    expect(one.getMenuIcon(REMOVE_ROW)).toBeNull()
  })
})

describe('the menu over the canvas', () => {
  it('draws the entries of the slot over the vault root of its own tab', () => {
    const one = setUp()

    one.openOver(null)

    expect(one.targets).toStrictEqual([CANVAS_TARGET])
    expect(one.menuItems.value.map((item) => item.id)).toStrictEqual([NEW_NOTE_ROW])
  })
})

describe('a chosen row', () => {
  it('runs its command on the note the menu is over and closes the menu', async () => {
    const one = setUp()
    one.openOver(one.map.getNodeId('Child.md'))

    one.chooseMenuItem(OPEN_ROW)
    await settle()

    expect(one.ran).toStrictEqual([['app:file.open', NOTE_TARGET]])
    expect(one.request.value).toBeNull()
  })

  it('shows the note its command created', async () => {
    const one = setUp()
    one.openOver(null)

    one.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.ran).toStrictEqual([['app:note.create', CANVAS_TARGET]])
    expect(one.shown).toStrictEqual(['Untitled.md'])
  })

  it('shows nothing where its command created no note', async () => {
    const one = setUp({ madePath: '' })
    one.openOver(null)

    one.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.shown).toStrictEqual([])
  })

  it('shows no note for a command that does not create one', async () => {
    const one = setUp()
    one.openOver(one.map.getNodeId('Child.md'))

    one.chooseMenuItem(OPEN_ROW)
    await settle()

    expect(one.shown).toStrictEqual([])
  })

  it('says why where its command failed', async () => {
    const one = setUp({ isFailing: true })
    one.openOver(null)

    one.chooseMenuItem(NEW_NOTE_ROW)
    await settle()

    expect(one.messages).toHaveLength(1)
    expect(one.shown).toStrictEqual([])
  })

  it.each(['constructor', NEW_NOTE_ROW])(
    'runs nothing for a row the menu does not offer: %s',
    async (row) => {
      const one = setUp()
      one.openOver(one.map.getNodeId('Child.md'))

      one.chooseMenuItem(row)
      await settle()

      expect(one.ran).toStrictEqual([])
    },
  )

  it('runs nothing while no menu is open', async () => {
    const one = setUp()

    one.chooseMenuItem(OPEN_ROW)
    await settle()

    expect(one.ran).toStrictEqual([])
  })
})

describe('dismissing the menu', () => {
  it('closes it and dismisses what else is open over the plex', () => {
    const one = setUp()
    one.openOver(one.map.getNodeId('Child.md'))

    one.dismiss()

    expect(one.request.value).toBeNull()
    expect(one.dismissed).toStrictEqual(['others'])
  })
})

describe('the icon of a node', () => {
  it('is the icon of the tab kind of its note, and none for a note without one', () => {
    const one = setUp()

    expect(one.getNodeIcon(one.sample)).toBe(SAMPLE_ICON)
    expect(one.getNodeIcon(one.map.getNodeId('Child.md'))).toBeNull()
  })
})

describe('the note created without the menu', () => {
  it('is created in the vault root and shown', async () => {
    const one = setUp()

    await one.makeNote()

    expect(one.ran).toStrictEqual([['app:note.create', CANVAS_TARGET]])
    expect(one.shown).toStrictEqual(['Untitled.md'])
  })

  it('is not shown where the command created none', async () => {
    const one = setUp({ madePath: '' })

    await one.makeNote()

    expect(one.shown).toStrictEqual([])
  })
})
