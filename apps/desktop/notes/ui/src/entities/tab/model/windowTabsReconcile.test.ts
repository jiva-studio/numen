import { describe, expect, it } from 'vitest'
import { effectScope, onScopeDispose } from 'vue'
import { openTab, getPanes } from '@numen/workbench'
import type { Workspace } from '@numen/workbench'
import type { FileKind } from '@/shared/model/fileTypes'
import type { AnyTabKind, WindowHandle } from '../lib/kinds'
import { createFileOpeners } from './openers'
import { openInScope } from './tabStore'
import { createTestTabs } from '@/testing/tabs'

function rethrow(error: unknown): never {
  throw error
}

type Hooks = NonNullable<AnyTabKind['display']> &
  NonNullable<AnyTabKind['events']> &
  NonNullable<AnyTabKind['address']>

type KindOptions = Partial<
  Pick<AnyTabKind, 'kind' | 'pluginId' | 'open' | 'pane' | 'getTitle'> & Hooks
>

const PART_OF_HOOK: Readonly<Record<keyof Hooks, 'display' | 'events' | 'address'>> = {
  onShow: 'display',
  getMark: 'display',
  icon: 'display',
  placement: 'display',
  isTool: 'display',
  onClose: 'events',
  onDestroy: 'events',
  flushPending: 'events',
  receiveText: 'events',
  onKeyPress: 'events',
  isAsking: 'events',
  getState: 'address',
  getIdentity: 'address',
  canShow: 'address',
  navigate: 'address',
  getTarget: 'address',
  getAddress: 'address',
  getOpenTab: 'address',
  createFile: 'address',
}

const groupHooks = (hooks: Partial<Hooks>) => {
  const parts: Record<string, Record<string, object>> = {}
  for (const [name, hook] of Object.entries(hooks)) {
    if (hook === undefined) continue
    const group = PART_OF_HOOK[name as keyof Hooks]
    parts[group] ??= {}
    parts[group][name] = hook as object
  }
  return parts as Pick<AnyTabKind, 'display' | 'events' | 'address'>
}

const kind = ({ isKept = false, ...options }: KindOptions & { isKept?: boolean } = {}) => {
  const openedTab: string[] = []
  const closedPaths: string[] = []
  const observed: string[] = []
  const { kind: kindId, pluginId, open, pane, getTitle, ...hooks } = options
  const one: AnyTabKind = {
    kind: kindId ?? 'thing',
    ...(pluginId === undefined ? {} : { pluginId }),
    open:
      open ??
      ((targetPath: string) => {
        openedTab.push(targetPath)
        return { targetPath, title: targetPath || 'a thing' }
      }),
    pane: pane ?? {},
    getTitle: getTitle ?? ((state: { title: string }) => state.title),
    ...groupHooks({
      onClose: (state: { targetPath: string }) => {
        closedPaths.push(state.targetPath)
        return !isKept
      },
      onShow: (state: { targetPath: string }) => {
        observed.push(state.targetPath)
      },
      ...hooks,
    }),
  }
  return { declared: () => one, one, opened: openedTab, closedPaths, inspected: observed }
}

const notifiedCalls = (declared: readonly ((handle: WindowHandle) => AnyTabKind)[]) => {
  const window = createTestTabs()
  window.kinds.registerKinds(declared.map((one) => one(window.handle)))
  return window
}

const onScreen = (layout: Workspace) => getPanes(layout.root).flatMap((pane) => pane.tabs)

describe('the window going', () => {
  it('says so to every tab, and waits for none of them', async () => {
    const thing = kind({ isKept: true })
    const window = notifiedCalls([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    await window.tabs.openTabOfKind('thing', 'Two.md')

    window.panes.closeAll()

    expect(thing.closedPaths).toEqual(['One.md', 'Two.md'])
  })

  it('lets a kind that has its own way of going take it, and asks no more', async () => {
    const going: string[] = []
    const thing = kind({
      onDestroy: (state: { targetPath: string }) => going.push(state.targetPath),
    })
    const window = notifiedCalls([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')

    window.panes.closeAll()

    expect(going).toEqual(['One.md'])
    expect(thing.closedPaths).toEqual([])
  })
})

describe('reconciling tabs for a path', () => {
  it('closes existing tabs of a different kind for the same path', async () => {
    const noteKind = kind({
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
    const sampleKind = kind({
      kind: 'sample',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([() => noteWithoutDisplay, sampleKind.declared])

    const noteTabId = await window.tabs.openTabOfKind('note', 'Shapes.md')
    expect(window.tabs.tabs.value.map((t) => t.id)).toContain(noteTabId)

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(noteKind.closedPaths).toEqual(['Shapes.md'])
    expect(window.tabs.getTab(noteTabId)).toBeNull()
  })

  it('keeps existing tabs when the kind matches', async () => {
    const noteKind = kind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([noteKind.declared])

    const noteTabId = await window.tabs.openTabOfKind('note', 'Note.md')
    window.panes.reconcileTab('Note.md', 'note')

    expect(noteKind.closedPaths).toEqual([])
    expect(window.tabs.getTab(noteTabId)).not.toBeNull()
  })

  it('preserves the tabs of a kind that declares itself a tool', async () => {
    const plexKind = kind({
      kind: 'plex',
      isTool: true,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const noteKind = kind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([plexKind.declared, noteKind.declared])

    const plexTabId = await window.tabs.openTabOfKind('plex', 'Graph.md')
    const noteTabId = await window.tabs.openTabOfKind('note', 'Graph.md')

    window.panes.reconcileTab('Graph.md', 'sample')

    expect(noteKind.closedPaths).toEqual(['Graph.md'])
    expect(plexKind.closedPaths).toEqual([])
    expect(window.tabs.getTab(plexTabId)).not.toBeNull()
    expect(window.tabs.getTab(noteTabId)).toBeNull()
  })

  it('reconciles and opens the new tab when a file kind changes on reopen', async () => {
    const noteKind = kind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const sampleKind = kind({
      kind: 'sample',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([noteKind.declared, sampleKind.declared])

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

describe('a window with nothing open', () => {
  it('has one pane named main, laid out horizontally and focused', () => {
    const window = notifiedCalls([])

    expect(window.panes.layout.value.axis).toBe('horizontal')
    expect(window.panes.layout.value.focus).toBe('main')
    expect(window.panes.layout.value.root).toMatchObject({ kind: 'pane', id: 'main', tabs: [] })
  })

  it('calls a tab nothing where its kind gives no title', async () => {
    const untitledKind = kind()
    delete untitledKind.one.getTitle
    const window = notifiedCalls([untitledKind.declared])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.tabs.tabs.value).toEqual([{ id, title: '' }])
  })
})

describe('what a tab of a kind holds, requested by kind', () => {
  it('is nothing for an identity the window does not hold', () => {
    const window = notifiedCalls([kind().declared])

    expect(window.handle.getTabState('thing', 'missing')).toBeNull()
  })

  it('is nothing where the tab is of another kind', async () => {
    const window = notifiedCalls([kind().declared, kind({ kind: 'other' }).declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.handle.getTabState('other', id)).toBeNull()
    expect(window.handle.getTabState('thing', id)).toEqual({
      targetPath: 'Note.md',
      title: 'Note.md',
    })
  })
})

describe('what a tab watches', () => {
  /** A kind whose tabs watch something that records when it is release. */
  const watching = () => {
    const stoppedTabs: string[] = []
    const one = kind({
      open: (targetPath: string) => {
        onScopeDispose(() => stoppedTabs.push(targetPath))
        return { targetPath, title: targetPath }
      },
    })
    return { stopped: stoppedTabs, one }
  }

  it('is release when the tab closes itself', async () => {
    const watch = watching()
    const window = notifiedCalls([watch.one.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.handle.closeTab(id)

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('is release when the tab is release', async () => {
    const watch = watching()
    const window = notifiedCalls([watch.one.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.closeTab(id)

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('is released when the window closes', async () => {
    const watch = watching()
    const window = notifiedCalls([watch.one.declared])
    await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.closeAll()

    expect(watch.stopped).toEqual(['Note.md'])
  })

  it('outlives the scope the tab was opened from', async () => {
    const watch = watching()
    const window = notifiedCalls([watch.one.declared])
    const parent = effectScope()

    await parent.run(() => window.tabs.openTabOfKind('thing', 'Note.md'))
    parent.stop()

    expect(watch.stopped).toEqual([])
  })

  it('is no trouble to close for an identity the window does not hold', () => {
    const window = notifiedCalls([kind().declared])

    expect(() => window.handle.closeTab('missing')).not.toThrow()
  })

  it('rejects opening a tab in an effect scope that is already stopped', () => {
    const stopped = effectScope()
    stopped.stop()

    expect(() => openInScope(stopped, () => ({}))).toThrow('the scope of the tab is not active')
  })
})

describe('a tab opened alongside', () => {
  it('lands in a new pane on the right, in a horizontal layout', async () => {
    const window = notifiedCalls([kind().declared])
    const one = await window.tabs.openTabOfKind('thing', 'One.md')

    const two = await window.handle.openTabAdjacent('thing', 'Two.md')

    expect(getPanes(window.panes.layout.value.root).map((pane) => pane.tabs)).toEqual([
      [one],
      [two],
    ])
    expect(window.panes.layout.value.axis).toBe('horizontal')
  })

  it('draws a plugin unavailable tab alongside for a kind the window was never notified about', async () => {
    const window = notifiedCalls([kind().declared])
    await window.tabs.openTabOfKind('thing', 'One.md')

    const id = await window.handle.openTabAdjacent('nothing', 'Two.md')

    expect(id).toBe('nothing:Two.md')
    expect(onScreen(window.panes.layout.value)).toContain(id)
  })
})

describe('the tab in front, with the pane in front unknown to the layout', () => {
  it('is nothing', async () => {
    const window = notifiedCalls([kind().declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    window.panes.layout.value = { ...window.panes.layout.value, focus: 'ghost' }

    expect(window.handle.getFrontTab()).toBeNull()
  })
})

describe('a key struck on the window, offered in turn', () => {
  /**
   * Tabs of a kind that records which of them were offered the key and accept it
   * only where configured.
   */
  const createKeyRecorderTab = (takes: string) => {
    const proposed: string[] = []
    const one = kind({
      onKeyPress: (state: { targetPath: string }) => {
        proposed.push(state.targetPath)
        return state.targetPath === takes
      },
    })
    return { actions: proposed, one }
  }
  const strike = new KeyboardEvent('keydown', { key: 'a' })

  it('routes to the pane in front, then to the rest from the one the person was last in', async () => {
    const sampleTab = createKeyRecorderTab('none')
    const window = notifiedCalls([sampleTab.one.declared])
    const first = await window.tabs.openTabOfKind('thing', 'A')
    await window.handle.openTabAdjacent('thing', 'B')
    await window.handle.openTabAdjacent('thing', 'C')
    window.panes.show(first)

    expect(window.panes.onKeyPress(strike)).toBe(false)

    expect(sampleTab.actions).toEqual(['A', 'C', 'B'])
  })

  it('is taken by the first tab that reads it, and by no later one', async () => {
    const recorder = createKeyRecorderTab('C')
    const window = notifiedCalls([recorder.one.declared])
    const first = await window.tabs.openTabOfKind('thing', 'A')
    await window.handle.openTabAdjacent('thing', 'B')
    await window.handle.openTabAdjacent('thing', 'C')
    window.panes.show(first)

    expect(window.panes.onKeyPress(strike)).toBe(true)

    expect(recorder.actions).toEqual(['A', 'C'])
  })

  it('is not offered to a tab hidden behind another in its pane', async () => {
    const recorder = createKeyRecorderTab('none')
    const window = notifiedCalls([recorder.one.declared])
    await window.tabs.openTabOfKind('thing', 'Hidden')
    await window.tabs.openTabOfKind('thing', 'Shown')

    window.panes.onKeyPress(strike)

    expect(recorder.actions).toEqual(['Shown'])
  })

  it('is no trouble for a layout drawing a tab the window does not hold', () => {
    const window = notifiedCalls([kind().declared])
    window.panes.layout.value = openTab(window.panes.layout.value, 'ghost')

    expect(window.panes.onKeyPress(strike)).toBe(false)
  })

  it('is offered to the tabs on screen while the pane in front is unknown to the layout', async () => {
    const recorder = createKeyRecorderTab('A')
    const window = notifiedCalls([recorder.one.declared])
    await window.tabs.openTabOfKind('thing', 'A')
    window.panes.layout.value = { ...window.panes.layout.value, focus: 'ghost' }

    expect(window.panes.onKeyPress(strike)).toBe(true)
    expect(recorder.actions).toEqual(['A'])
  })
})

describe('a tab release', () => {
  it('closes where its kind has nothing to finish', async () => {
    const simpleKind = kind()
    delete simpleKind.one.events?.onClose
    const window = notifiedCalls([simpleKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.panes.closeTab(id)).toBe(true)

    expect(window.tabs.getTab(id)).toBeNull()
  })
})

describe('reconciling tabs for a path, by what a tab relies on', () => {
  it('leaves a tab with no path alone when requested for no path', async () => {
    const pathlessKind = kind({ kind: 'bare' })
    const window = notifiedCalls([pathlessKind.declared])
    const id = await window.tabs.openTabOfKind('bare', 'x')

    window.panes.reconcileTab('', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
    expect(pathlessKind.closedPaths).toEqual([])
  })

  it('leaves a tab of another kind alone where it relies on another path', async () => {
    const note = kind({
      kind: 'note',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Other.md')

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
  })

  it('reads the path from the target where the kind has no open tab', async () => {
    const note = kind({
      kind: 'note',
      getTarget: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })

  it('reads the path from the target where the open tab has none', async () => {
    const note = kind({
      kind: 'note',
      getOpenTab: () => ({ path: '' }),
      getTarget: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })
})

describe('a tab opened on nothing', () => {
  it('is opened by its kind on the empty address, in front or alongside', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])

    await window.tabs.openTabOfKind('thing')
    await window.handle.openTabAdjacent('thing')

    expect(thing.opened).toEqual(['', ''])
  })
})

describe('a window going, with kinds that say nothing about it', () => {
  it('closes without a word to a tab whose kind has neither way of going', async () => {
    const closingKind = kind()
    delete closingKind.one.events?.onClose
    const window = notifiedCalls([closingKind.declared])
    await window.tabs.openTabOfKind('thing', 'x')

    expect(() => window.panes.closeAll()).not.toThrow()
  })
})

describe('reconciling tabs for a path, by what a tab names', () => {
  it('leaves a tab alone whose kind says nothing of at its current position', async () => {
    const pathlessKind = kind({ kind: 'bare' })
    const window = notifiedCalls([pathlessKind.declared])
    const id = await window.tabs.openTabOfKind('bare', 'x')

    expect(() => window.panes.reconcileTab('x', 'sample')).not.toThrow()

    expect(window.tabs.getTab(id)).not.toBeNull()
  })

  it('reads the file from the target where it names no path', async () => {
    const note = kind({
      kind: 'note',
      getTarget: (state: { targetPath: string }) => ({ file: state.targetPath }),
    })
    const window = notifiedCalls([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).toBeNull()
  })

  it('leaves a tab alone whose target names neither path nor file', async () => {
    const note = kind({ kind: 'note', getTarget: () => ({}) })
    const window = notifiedCalls([note.declared])
    const id = await window.tabs.openTabOfKind('note', 'Shapes.md')

    window.panes.reconcileTab('Shapes.md', 'sample')

    expect(window.tabs.getTab(id)).not.toBeNull()
  })
})

describe('a tab created without being shown', () => {
  it('is opened by its kind on the empty address', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])

    const id = await window.tabs.createTab('thing')

    expect(thing.opened).toEqual([''])
    expect(onScreen(window.panes.layout.value)).not.toContain(id)
  })
})
