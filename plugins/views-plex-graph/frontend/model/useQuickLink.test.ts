/**
 * What a confirmed quick link writes into the vault, and where the plex goes after it.
 */
import { describe, expect, it } from 'vitest'
import type { JsonValue } from '@numen/plugin-sdk'
import { createVault, viewOn } from '../fixtures'
import { buildTabDeps, readLookOf } from '../fixtures/plexTab'
import type { PlexRelation } from '../lib/plexGraph'
import { createNodeIdMap } from '../lib/nodeIdMap'
import type { PlexTabDeps } from './plexDeps'
import { useQuickLink } from './useQuickLink'

interface SetUpOptions {
  readonly takes?: boolean
  readonly settings?: Record<string, JsonValue>
  readonly searchNames?: PlexTabDeps['searchNames']
}

const setUp = ({ takes = true, settings = {}, searchNames }: SetUpOptions = {}) => {
  const { view, went } = viewOn('Root.md', ['Other.md'])
  const { editor, made, joined } = createVault(takes)
  const map = createNodeIdMap()
  const messages: string[] = []
  const deps = buildTabDeps(editor, {
    look: readLookOf(settings),
    window: { showMessage: (text) => messages.push(text) },
    ...(searchNames ? { searchNames } : {}),
  })
  const quickLink = useQuickLink(view, deps, map)
  const open = (relation: PlexRelation, from = map.getNodeId('Root.md')) =>
    quickLink.openQuickLink({ from, relation, at: { x: 100, y: 200 } })
  return { ...quickLink, open, map, made, joined, went, messages }
}

describe('the quick link', () => {
  it('holds the request it was opened with until it is dismissed', () => {
    const one = setUp()
    const from = one.map.getNodeId('Root.md')

    one.open('parent')
    expect(one.quickLink.value).toStrictEqual({ from, relation: 'parent', at: { x: 100, y: 200 } })

    one.dismissQuickLink()
    expect(one.quickLink.value).toBeNull()
  })
})

describe('a confirmed quick link', () => {
  it('creates a note in the relation of the request and closes', async () => {
    const one = setUp()
    one.open('child')

    await one.confirmQuickLink('Compost', false)

    expect(one.made).toStrictEqual([['Root.md', 'child']])
    expect(one.joined).toStrictEqual([])
    expect(one.quickLink.value).toBeNull()
  })

  it('joins an existing note in the relation of the request and closes', async () => {
    const one = setUp()
    one.open('jump')

    await one.confirmQuickLink('Other.md', true)

    expect(one.joined).toStrictEqual([['Root.md', 'Other.md', 'jump']])
    expect(one.made).toStrictEqual([])
    expect(one.quickLink.value).toBeNull()
  })

  it.each([
    { settings: {}, created: 'Compost.md', linked: 'Root.md' },
    {
      settings: { activateCreated: false, activateLinked: true },
      created: 'Root.md',
      linked: 'Other.md',
    },
    {
      settings: { activateCreated: true, activateLinked: true },
      created: 'Compost.md',
      linked: 'Other.md',
    },
  ])(
    'goes to $created after creating and to $linked after linking with $settings',
    async ({ settings, created, linked }) => {
      const one = setUp({ settings })

      one.open('child')
      await one.confirmQuickLink('Compost', false)
      one.open('child')
      await one.confirmQuickLink('Other.md', true)

      expect(one.went).toStrictEqual([created, linked])
    },
  )

  it('creates a note with the title without the spaces around it', async () => {
    const one = setUp()
    one.open('child')

    await one.confirmQuickLink('  Compost ', false)

    expect(one.went).toStrictEqual(['Compost.md'])
  })

  it.each([
    { kind: 'a created note', title: 'Compost', isExisting: false },
    { kind: 'an existing note', title: 'Other.md', isExisting: true },
  ])('says why and stays where the vault refuses $kind', async ({ title, isExisting }) => {
    const one = setUp({ takes: false })
    one.open('child')

    await one.confirmQuickLink(title, isExisting)

    expect(one.made.length + one.joined.length).toBe(1)
    expect(one.messages).toHaveLength(1)
    expect(one.went).toStrictEqual([])
  })
})

describe('a quick link that writes nothing', () => {
  it.each([true, false])('is one that is not open, existing note: %s', async (isExisting) => {
    const one = setUp()

    await one.confirmQuickLink('Other.md', isExisting)

    expect([one.made, one.joined, one.went]).toStrictEqual([[], [], []])
  })

  it('is one confirmed with a title of spaces', async () => {
    const one = setUp()
    one.open('child')

    await one.confirmQuickLink('   ', false)

    expect([one.made, one.went]).toStrictEqual([[], []])
    expect(one.quickLink.value).toBeNull()
  })

  it.each([true, false])(
    'is one from a node the picture never drew, existing note: %s',
    async (isExisting) => {
      const one = setUp()
      one.open('jump', 'nowhere')

      await one.confirmQuickLink('Other.md', isExisting)

      expect([one.made, one.joined, one.went]).toStrictEqual([[], [], []])
    },
  )

  it('is one in a relation the vault writes no link for', async () => {
    const one = setUp()
    one.open('sibling')

    await one.confirmQuickLink('Other.md', true)

    expect([one.joined, one.went]).toStrictEqual([[], []])
  })
})

describe('the notes a quick link offers', () => {
  it('are the path and the title of each note the search finds', async () => {
    const queries: string[] = []
    const found = [{ path: 'Note.md', title: 'Note', score: 1 }]
    const one = setUp({
      searchNames: async (query) => {
        queries.push(query)
        return found
      },
    })

    expect(await one.searchNotes('test')).toStrictEqual([{ path: 'Note.md', title: 'Note' }])
    expect(queries).toStrictEqual(['test'])
  })

  it('are none in a window that cannot search', async () => {
    expect(await setUp().searchNotes('test')).toStrictEqual([])
  })
})
