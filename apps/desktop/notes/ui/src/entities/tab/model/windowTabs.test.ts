import { describe, expect, it } from 'vitest'
import { getPanes } from '@numen/workbench'
import type { WindowHandle } from '../lib/kinds'
import { createKind, createTabsOfKinds, getTabsOnScreen } from '@/testing/tabKind'
import { createTestTabs } from '@/testing/tabs'

describe('the parts of the tabs of a window', () => {
  it('holds each operation in the part of its responsibility', () => {
    const window = createTestTabs()

    expect(Object.keys(window.tabs).sort()).toStrictEqual([
      'createTab',
      'getTab',
      'navigateTab',
      'navigateTabsAt',
      'openTabAdjacentOfKind',
      'openTabOfKind',
      'reopenTab',
      'tabs',
    ])
    expect(Object.keys(window.kinds).sort()).toStrictEqual([
      'closeTabsOfPlugin',
      'createFileOfKind',
      'findKind',
      'findKindIcon',
      'hasKind',
      'registerKind',
      'registerKinds',
    ])
    expect(Object.keys(window.panes).sort()).toStrictEqual([
      'closeAll',
      'closeTab',
      'finishClose',
      'layout',
      'onKeyPress',
      'onTabShown',
      'reconcileTab',
      'show',
    ])
    expect(Object.keys(window.restored).sort()).toStrictEqual([
      'openPlacedTabs',
      'openSavedTab',
      'restoreTabs',
    ])
    expect(window.dragged.value).toStrictEqual([])
  })
})

describe('a window with nothing open', () => {
  it('has one pane named main, laid out horizontally and focused', () => {
    const window = createTabsOfKinds([])

    expect(window.panes.layout.value.axis).toBe('horizontal')
    expect(window.panes.layout.value.focus).toBe('main')
    expect(window.panes.layout.value.root).toMatchObject({ kind: 'pane', id: 'main', tabs: [] })
  })

  it('calls a tab nothing where its kind gives no title', async () => {
    const untitledKind = createKind()
    delete untitledKind.one.getTitle
    const window = createTabsOfKinds([untitledKind.declared])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.tabs.tabs.value).toEqual([{ id, title: '' }])
  })
})

describe('a tab of a kind', () => {
  it('is opened by the kind, drawn, and called what the kind calls it', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(thing.opened).toEqual(['Note.md'])
    expect(getTabsOnScreen(window.panes.layout.value)).toContain(id)
    expect(window.tabs.tabs.value).toEqual([{ id, title: 'Note.md' }])
    expect(window.tabs.getTab(id)?.state).toEqual({ targetPath: 'Note.md', title: 'Note.md' })
  })

  it('carries the word its kind gives it, and none where the kind gives none', async () => {
    const marked = createKind({
      getMark: (state: { targetPath: string }) => (state.targetPath ? 'unsaved' : undefined),
    })
    const window = createTabsOfKinds([marked.declared])

    const one = await window.tabs.openTabOfKind('thing', 'Note.md')
    const other = await window.tabs.openTabOfKind('thing')

    expect(window.tabs.tabs.value.find((tab) => tab.id === one)?.mark).toBe('unsaved')
    expect(window.tabs.tabs.value.find((tab) => tab.id === other)).not.toHaveProperty('mark')
  })

  it('is a tab of its own each time, for a kind that takes no identity', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])

    const one = await window.tabs.openTabOfKind('thing')
    const other = await window.tabs.openTabOfKind('thing')

    expect(one).not.toBe(other)
    expect(thing.opened).toHaveLength(2)
  })

  it('is the tab already open, for a kind whose identity is what it opens on', async () => {
    const thing = createKind({
      getIdentity: (targetPath: string) => targetPath,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
      navigate: (state: { targetPath: string }, path: string) => {
        state.targetPath = path
      },
    })
    const other = createKind({
      kind: 'other',
      getIdentity: (targetPath: string) => targetPath,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const singleton = createKind({
      kind: 'singleton',
      getIdentity: () => 'only',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = createTabsOfKinds([thing.declared, other.declared, singleton.declared])

    await window.tabs.openTabOfKind('other', 'Note.md')
    await window.tabs.openTabOfKind('thing', 'Other.md')
    const one = await window.tabs.openTabOfKind('thing', 'Note.md')
    const again = await window.tabs.openTabOfKind('thing', 'Note.md')
    expect(again).toBe(one)
    expect(thing.opened).toEqual(['Other.md', 'Note.md'])

    // After navigating `one` ('thing:Note.md') to 'Renamed.md', opening 'Renamed.md' finds `one` via findOpenTabAt
    const moved: string[] = []
    await window.tabs.navigateTabsAt('Note.md', 'Renamed.md', (id) => moved.push(id))
    expect(moved).toEqual([one])
    expect(await window.tabs.openTabOfKind('thing', 'Renamed.md')).toBe(one)

    // Opening 'Note.md' again when 'thing:Note.md' points to 'Renamed.md' allocates a new id
    const secondId = await window.tabs.openTabOfKind('thing', 'Note.md')
    expect(secondId).not.toBe(one)

    // Singleton with empty targetPath reuses candidateId even when existingPath is non-empty
    const singleFirst = await window.tabs.openTabOfKind('singleton', 'First.md')
    expect(await window.tabs.openTabOfKind('singleton', '')).toBe(singleFirst)
  })

  it('is the tab already open at its address, for a kind that holds no file', async () => {
    const chat = createKind({
      kind: 'chat',
      getIdentity: (targetPath: string) => targetPath || 'new',
      getAddress: (state: { targetPath: string }) => state.targetPath || 'numen://chat/new',
      getTarget: () => ({ path: 'Focused.md' }),
    })
    const window = createTabsOfKinds([chat.declared])

    const started = await window.tabs.openTabOfKind('chat')
    const saved = await window.tabs.openTabOfKind('chat', 'numen://chat/saved')

    expect(await window.tabs.openTabOfKind('chat', 'numen://chat/new')).toBe(started)
    expect(await window.tabs.openTabOfKind('chat', 'numen://chat/saved')).toBe(saved)
    expect(await window.tabs.openTabOfKind('chat', 'Focused.md')).not.toBe(started)
  })

  it('is a tab of its own where another kind names one after the same thing', async () => {
    const thing = createKind({ getIdentity: (targetPath: string) => targetPath })
    const other = createKind({ kind: 'other', getIdentity: (targetPath: string) => targetPath })
    const window = createTabsOfKinds([thing.declared, other.declared])

    const one = await window.tabs.openTabOfKind('thing', 'Note.md')
    const another = await window.tabs.openTabOfKind('other', 'Note.md')

    expect(another).not.toBe(one)
    expect(window.tabs.getTab(one)?.kind.kind).toBe('thing')
    expect(window.tabs.getTab(another)?.kind.kind).toBe('other')
  })

  it('is a placeholder tab for a kind the window was never notified about', async () => {
    const window = createTabsOfKinds([createKind().declared])

    const id = await window.tabs.openTabOfKind('nothing', 'notes/One.md')

    expect(id).toBe('nothing:notes/One.md')
    expect(getTabsOnScreen(window.panes.layout.value)).toEqual([id])
    expect(window.tabs.getTab(id)?.kind.kind).toBe('nothing')
    expect(window.tabs.getTab(id)?.kind.getTitle?.(window.tabs.getTab(id)!.state)).toBe('One.md')
    expect(
      window.tabs.getTab(id)?.kind.address?.getOpenTab?.(window.tabs.getTab(id)!.state),
    ).toEqual({
      path: 'notes/One.md',
    })
  })
})

describe('what a tab of a kind holds, requested by kind', () => {
  it('is nothing for an identity the window does not hold', () => {
    const window = createTabsOfKinds([createKind().declared])

    expect(window.handle.getTabState('thing', 'missing')).toBeNull()
  })

  it('is nothing where the tab is of another kind', async () => {
    const window = createTabsOfKinds([
      createKind().declared,
      createKind({ kind: 'other' }).declared,
    ])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.handle.getTabState('other', id)).toBeNull()
    expect(window.handle.getTabState('thing', id)).toEqual({
      targetPath: 'Note.md',
      title: 'Note.md',
    })
  })
})

describe('a tab opened on nothing', () => {
  it('is opened by its kind on the empty address, in front or alongside', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])

    await window.tabs.openTabOfKind('thing')
    await window.handle.openTabAdjacent('thing')

    expect(thing.opened).toEqual(['', ''])
  })
})

describe('a tab created without being shown', () => {
  it('is opened by its kind on the empty address', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])

    const id = await window.tabs.createTab('thing')

    expect(thing.opened).toEqual([''])
    expect(getTabsOnScreen(window.panes.layout.value)).not.toContain(id)
  })
})

describe('a tab opened alongside', () => {
  it('lands in a new pane on the right, in a horizontal layout', async () => {
    const window = createTabsOfKinds([createKind().declared])
    const one = await window.tabs.openTabOfKind('thing', 'One.md')

    const two = await window.handle.openTabAdjacent('thing', 'Two.md')

    expect(getPanes(window.panes.layout.value.root).map((pane) => pane.tabs)).toEqual([
      [one],
      [two],
    ])
    expect(window.panes.layout.value.axis).toBe('horizontal')
  })
})

describe('what a kind is given', () => {
  it('lets it open a tab of another kind, and put one it holds in front', async () => {
    const other = createKind({ kind: 'other' })
    let handle: WindowHandle | null = null
    const thing = createKind()
    const window = createTabsOfKinds([
      (provided: WindowHandle) => ((handle = provided), thing.one),
      other.declared,
    ])

    const openedTab = await handle!.openTab('other', 'Note.md')
    const mine = await window.tabs.openTabOfKind('thing')
    expect(window.handle.getFrontTab()?.id).toBe(mine)
    handle!.show(openedTab)

    expect(window.handle.getFrontTab()?.id).toBe(openedTab)
    expect(other.opened).toEqual(['Note.md'])
    expect(getTabsOnScreen(window.panes.layout.value)).toContain(mine)
    expect(window.tabs.getTab(openedTab)).not.toBeNull()
    expect(handle!.listTabs('other')).toStrictEqual([
      { id: openedTab, state: { targetPath: 'Note.md', title: 'Note.md' } },
    ])
  })
})

describe('the tab now on screen', () => {
  it('is notified, so its contents have room to measure', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.onTabShown(id)

    expect(thing.inspected).toEqual(['Note.md'])
  })

  it('is nothing to a window that no longer holds it', () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])

    window.panes.onTabShown('gone')

    expect(thing.inspected).toEqual([])
  })
})

describe('the tab the person is looking at', () => {
  it('is the one showing in the pane in front, with its kind and its contents', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    const two = await window.tabs.openTabOfKind('thing', 'Two.md')

    expect(window.handle.getFrontTab()).toEqual({
      id: two,
      kind: 'thing',
      state: { targetPath: 'Two.md', title: 'Two.md' },
    })
  })

  it('is the tab of the pane in front, whichever pane reported itself last', async () => {
    const thing = createKind()
    const other = createKind({ kind: 'other' })
    const window = createTabsOfKinds([thing.declared, other.declared])
    const zero = await window.tabs.openTabOfKind('thing', 'Zero.md')
    const one = await window.tabs.openTabOfKind('thing', 'One.md')
    const two = await window.handle.openTabAdjacent('thing', 'Two.md')
    await window.tabs.openTabOfKind('other', 'Other.md')
    window.panes.show(one)
    window.panes.onTabShown(zero)
    // Every pane reports the tab it is showing when it renders.
    window.panes.onTabShown(two)

    expect(window.handle.getFrontTab()?.id).toBe(one)
    expect(window.handle.findLastTab('thing')?.id).toBe(two)
    expect(window.handle.listTabs('thing').map((t) => t.id)).toStrictEqual([one, zero, two])
  })

  it('answers under no kind for a tab the window has release', async () => {
    const thing = createKind()
    const window = createTabsOfKinds([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    window.panes.closeTab(id, () => undefined)

    expect(window.handle.getFrontTab()).toEqual({ id, kind: null, state: null })
  })

  it('is nothing while the pane in front holds no tab', () => {
    const window = createTabsOfKinds([createKind().declared])

    expect(window.handle.getFrontTab()).toBeNull()
  })
})

describe('the tab in front, with the pane in front unknown to the layout', () => {
  it('is nothing', async () => {
    const window = createTabsOfKinds([createKind().declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    window.panes.layout.value = { ...window.panes.layout.value, focus: 'ghost' }

    expect(window.handle.getFrontTab()).toBeNull()
  })
})
