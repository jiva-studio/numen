/**
 * An open plex tab over a vault that changes: the tab, its view and its kind are the real ones, and the changes come
 * in the orders the core reports them in for a run of the agent, for its undo and for sync.
 */
import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import { NOTE_TYPE, type VaultChangeEvent } from '@numen/plugin-sdk'
import PlexGraphView from '../ui/PlexGraphView.vue'
import { createHost } from '../fixtures/host'
import { settle } from '../fixtures'
import type { NoteGraph } from '../lib/noteGraph'
import { createPlexKind } from './kind'
import { usePlexView } from './usePlexView'

const NO_NOTE: NoteGraph = {
  focus: { path: '', title: '' },
  focusType: NOTE_TYPE,
  related: [],
  noteConnections: [],
}

const getTitle = (path: string): string => path.replace(/\.md$/, '')

function createFamilyVault() {
  let links: readonly (readonly [parent: string, child: string])[] = [
    ['Kitchen.md', 'Cooking.md'],
    ['Cooking.md', 'Bread.md'],
    ['Cooking.md', 'Soup.md'],
  ]
  let release: (() => void) | null = null
  let gate: Promise<void> | null = null

  const readGraph = (path: string): NoteGraph => {
    if (!links.flat().includes(path)) return NO_NOTE
    const parents = links.filter(([, child]) => child === path).map(([parent]) => parent)
    const children = links.filter(([parent]) => parent === path).map(([, child]) => child)
    const createRelationMapper = (relation: 'parent' | 'child') => (one: string) => ({
      path: one,
      title: getTitle(one),
      type: NOTE_TYPE,
      relation,
    })
    return {
      focus: { path, title: getTitle(path) },
      focusType: NOTE_TYPE,
      related: [
        ...parents.map(createRelationMapper('parent')),
        ...children.map(createRelationMapper('child')),
      ],
      noteConnections: [],
    }
  }

  return {
    listRelatedNotes: async (paths: readonly string[]) => {
      const graphs = paths.map(readGraph)
      if (gate) await gate
      return graphs
    },
    rename: (from: string, to: string) => {
      const move = (path: string) => (path === from ? to : path)
      links = links.map(([parent, child]) => [move(parent), move(child)] as const)
    },
    add: (parent: string, child: string) => {
      links = [...links, [parent, child]]
    },
    remove: (path: string) => {
      links = links.filter((link) => !link.includes(path))
    },
    /** Holds back every answer until `release` is called. */
    hold: () => {
      gate = new Promise((resolve) => (release = resolve))
    },
    release: () => {
      gate = null
      release?.()
    },
  }
}

async function openPlex(path: string) {
  const vault = createFamilyVault()
  const { host } = createHost()
  const plexes = createPlexKind(host, () => usePlexView(vault), PlexGraphView)
  const state = effectScope(true).run(() => plexes.kind.open!(path, 'plex:1'))!
  await settle()
  const getNodes = (relation: string) =>
    (state.canvas.picture.value?.nodes ?? [])
      .filter((node) => node.relation === relation)
      .map((node) => node.title)
  return {
    vault,
    state,
    report: (event: VaultChangeEvent) => plexes.refresh(event),
    getPicture: () => ({
      focus: getNodes('focus'),
      parents: getNodes('parent'),
      children: getNodes('child'),
      error: state.canvas.view.error.value,
    }),
  }
}

const renamed = (from: string, to: string): VaultChangeEvent => ({
  paths: [],
  renamed: [{ from, to }],
})

describe('an open plex when the current note is renamed', () => {
  it('shows the note under its new name when the vault names the new file before the rename', async () => {
    const plex = await openPlex('Cooking.md')

    plex.vault.rename('Cooking.md', 'Cookery.md')
    await plex.report({ paths: ['Kitchen.md', 'Cookery.md', 'Cooking.md'] })
    await plex.report(renamed('Cooking.md', 'Cookery.md'))

    expect(plex.getPicture()).toStrictEqual({
      focus: ['Cookery'],
      parents: ['Kitchen'],
      children: ['Bread', 'Soup'],
      error: '',
    })
  })

  it('shows the note under its new name when it is renamed while a change of it is read', async () => {
    const plex = await openPlex('Cooking.md')

    plex.vault.hold()
    const reading = plex.report({ paths: ['Cooking.md'] })
    plex.vault.rename('Cooking.md', 'Cookery.md')
    const following = plex.report(renamed('Cooking.md', 'Cookery.md'))
    plex.vault.release()
    await Promise.all([reading, following])

    expect(plex.getPicture().focus).toStrictEqual(['Cookery'])
    expect(plex.state.canvas.view.here.value).toBe('Cookery.md')
  })

  it('shows the later changes of its notes', async () => {
    const plex = await openPlex('Cooking.md')
    plex.vault.rename('Cooking.md', 'Cookery.md')
    await plex.report({ paths: ['Cookery.md', 'Cooking.md'] })
    await plex.report(renamed('Cooking.md', 'Cookery.md'))

    plex.vault.rename('Bread.md', 'Loaf.md')
    await plex.report(renamed('Bread.md', 'Loaf.md'))
    plex.vault.rename('Kitchen.md', 'Home.md')
    await plex.report(renamed('Kitchen.md', 'Home.md'))
    plex.vault.add('Cookery.md', 'Salad.md')
    await plex.report({ paths: ['Salad.md'] })
    plex.vault.remove('Soup.md')
    await plex.report({ paths: ['Soup.md'] })

    expect(plex.getPicture()).toStrictEqual({
      focus: ['Cookery'],
      parents: ['Home'],
      children: ['Loaf', 'Salad'],
      error: '',
    })
  })
})

describe('an open plex when a note it is moving to is renamed', () => {
  it('moves to the note under its new name', async () => {
    const plex = await openPlex('Cooking.md')

    plex.vault.hold()
    const going = plex.state.canvas.view.go('Bread.md')
    plex.vault.rename('Bread.md', 'Loaf.md')
    const following = plex.report(renamed('Bread.md', 'Loaf.md'))
    plex.vault.release()
    await Promise.all([going, following])

    expect(plex.getPicture()).toStrictEqual({
      focus: ['Loaf'],
      parents: ['Cooking'],
      children: [],
      error: '',
    })
  })
})

describe('an open plex when a note related to the current one changes', () => {
  it.each([
    ['a child', 'Bread.md', 'Loaf.md', { parents: ['Kitchen'], children: ['Loaf', 'Soup'] }],
    ['a parent', 'Kitchen.md', 'Home.md', { parents: ['Home'], children: ['Bread', 'Soup'] }],
  ])('shows %s under its new name', async (_which, from, to, expected) => {
    const plex = await openPlex('Cooking.md')

    plex.vault.rename(from, to)
    await plex.report(renamed(from, to))

    expect(plex.getPicture()).toStrictEqual({ focus: ['Cooking'], error: '', ...expected })
  })

  it('shows an added child and leaves out a deleted one', async () => {
    const plex = await openPlex('Cooking.md')

    plex.vault.add('Cooking.md', 'Salad.md')
    await plex.report({ paths: ['Salad.md'] })
    plex.vault.remove('Soup.md')
    await plex.report({ paths: ['Soup.md'] })

    expect(plex.getPicture().children).toStrictEqual(['Bread', 'Salad'])
  })
})
