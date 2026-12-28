import { describe, expect, it } from 'vitest'
import type { FileKind } from '@/shared/model/fileTypes'
import type { AnyTabKind } from '../lib/kinds'
import { createFileOpeners } from './openers'
import { createKind, createTabsOfKinds } from '@/testing/tabKind'

function rethrow(error: unknown): never {
  throw error
}

describe('reconciling tabs for a path', () => {
  it('closes existing tabs of a different kind for the same path', async () => {
    const noteKind = createKind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const noteWithoutDisplay: AnyTabKind = {
      kind: noteKind.one.kind,
      open: noteKind.one.open,
      pane: noteKind.one.pane,
      ...(noteKind.one.getTitle ? { getTitle: noteKind.one.getTitle } : {}),
      ...(noteKind.one.events ? { events: noteKind.one.events } : {}),
      ...(noteKind.one.address ? { address: noteKind.one.address } : {}),
    }
    const sampleKind = createKind({
      kind: 'sample',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([() => noteWithoutDisplay, sampleKind.declared])

    const noteTabId = await window.tabs.openTabOfKind('note', 'Shapes.md')
    expect(window.tabs.tabs.value.map((t) => t.id)).toContain(noteTabId)

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(noteKind.closedPaths).toEqual(['Shapes.md'])
    expect(window.tabs.getTab(noteTabId)).toBeNull()
  })

  it('keeps existing tabs when the kind matches', async () => {
    const noteKind = createKind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([noteKind.declared])

    const noteTabId = await window.tabs.openTabOfKind('note', 'Note.md')
    await window.panes.reconcileTab('Note.md', 'note')

    expect(noteKind.closedPaths).toEqual([])
    expect(window.tabs.getTab(noteTabId)).not.toBeNull()
  })

  it('preserves the tabs of a kind that declares itself a tool', async () => {
    const plexKind = createKind({
      kind: 'plex',
      isTool: true,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const noteKind = createKind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([plexKind.declared, noteKind.declared])

    const plexTabId = await window.tabs.openTabOfKind('plex', 'Graph.md')
    const noteTabId = await window.tabs.openTabOfKind('note', 'Graph.md')

    await window.panes.reconcileTab('Graph.md', 'sample')

    expect(noteKind.closedPaths).toEqual(['Graph.md'])
    expect(plexKind.closedPaths).toEqual([])
    expect(window.tabs.getTab(plexTabId)).not.toBeNull()
    expect(window.tabs.getTab(noteTabId)).toBeNull()
  })

  it('reconciles and opens the new tab when a file kind changes on reopen', async () => {
    const noteKind = createKind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const sampleKind = createKind({
      kind: 'sample',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([noteKind.declared, sampleKind.declared])

    let fileKind: FileKind = { isNote: true, type: 'note', tabKind: 'note' }
    const openers = createFileOpeners({
      readFileKinds: async (paths) => new Map(paths.map((p) => [p, fileKind])),
      reconcileTab: window.panes.reconcileTab,
    })
    openers.registerEditor('note', (path) => {
      window.tabs.openTabOfKind('note', path).catch(rethrow)
    })
    openers.registerEditor('sample', (path) => {
      window.tabs.openTabOfKind('sample', path).catch(rethrow)
    })

    await openers.openFile('Animals.md')
    expect(window.tabs.tabs.value).toHaveLength(1)
    expect(window.tabs.getTab(window.tabs.tabs.value[0]!.id)?.kind.kind).toBe('note')

    fileKind = { isNote: true, type: 'sample', tabKind: 'sample' }
    await openers.openFile('Animals.md')

    expect(window.tabs.tabs.value).toHaveLength(1)
    expect(window.tabs.getTab(window.tabs.tabs.value[0]!.id)?.kind.kind).toBe('sample')
    expect(noteKind.closedPaths).toEqual(['Animals.md'])
  })
})

describe('reconciling tabs for a path, by what a tab relies on', () => {
  it('leaves a tab with no path alone when requested for no path', async () => {
    const pathlessKind = createKind({ kind: 'bare' })
    const window = createTabsOfKinds([pathlessKind.declared])
    const id = await window.tabs.openTabOfKind('bare', 'x')

    await window.panes.reconcileTab('', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
    expect(pathlessKind.closedPaths).toEqual([])
  })

  it('leaves a tab of another kind alone where it relies on another path', async () => {
    const note = createKind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Other.md')

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
  })

  it('reads the path from the target where the kind has no open tab', async () => {
    const note = createKind({
      kind: 'note',
      getTarget: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })

  it('reads the path from the target where the open tab has none', async () => {
    const note = createKind({
      kind: 'note',
      getOpenTab: () => ({ path: '' }),
      getTarget: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })
})

describe('reconciling tabs for a path, by what a tab names', () => {
  it('leaves a tab alone whose kind says nothing of at its current position', async () => {
    const pathlessKind = createKind({ kind: 'bare' })
    const window = createTabsOfKinds([pathlessKind.declared])
    const id = await window.tabs.openTabOfKind('bare', 'x')

    await window.panes.reconcileTab('x', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
  })

  it('reads the file from the target where it names no path', async () => {
    const note = createKind({
      kind: 'note',
      getTarget: (state: { targetPath: string }) => ({ file: state.targetPath }),
    })
    const window = createTabsOfKinds([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })

  it('leaves a tab alone whose target names neither path nor file', async () => {
    const note = createKind({ kind: 'note', getTarget: () => ({}) })
    const window = createTabsOfKinds([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    await window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
  })
})
