/**
 * The window managing tabs of tab kinds it has no knowledge of.
 *
 * The tests use a kind created for the test: the window's behavior toward a
 * kind is all a real kind can rely on.
 */
import { describe, expect, it, vi } from 'vitest'
import { getPanes } from '@numen/workbench'
import type { Workspace } from '@numen/workbench'
import type { AnyTabKind, WindowHandle } from '../lib/kinds'
import { createTestTabs } from '@/testing/tabs'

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

describe('a tab of a kind', () => {
  it('is opened by the kind, drawn, and called what the kind calls it', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(thing.opened).toEqual(['Note.md'])
    expect(onScreen(window.panes.layout.value)).toContain(id)
    expect(window.tabs.tabs.value).toEqual([{ id, title: 'Note.md' }])
    expect(window.tabs.getTab(id)?.state).toEqual({ targetPath: 'Note.md', title: 'Note.md' })
  })

  it('carries the word its kind gives it, and none where the kind gives none', async () => {
    const marked = kind({
      getMark: (state: { targetPath: string }) => (state.targetPath ? 'unsaved' : undefined),
    })
    const window = notifiedCalls([marked.declared])

    const one = await window.tabs.openTabOfKind('thing', 'Note.md')
    const other = await window.tabs.openTabOfKind('thing')

    expect(window.tabs.tabs.value.find((tab) => tab.id === one)?.mark).toBe('unsaved')
    expect(window.tabs.tabs.value.find((tab) => tab.id === other)).not.toHaveProperty('mark')
  })

  it('is a tab of its own each time, for a kind that takes no identity', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])

    const one = await window.tabs.openTabOfKind('thing')
    const other = await window.tabs.openTabOfKind('thing')

    expect(one).not.toBe(other)
    expect(thing.opened).toHaveLength(2)
  })

  it('is the tab already open, for a kind whose identity is what it opens on', async () => {
    const thing = kind({
      getIdentity: (targetPath: string) => targetPath,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
      navigate: (state: { targetPath: string }, path: string) => {
        state.targetPath = path
      },
    })
    const other = kind({
      kind: 'other',
      getIdentity: (targetPath: string) => targetPath,
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const singleton = kind({
      kind: 'singleton',
      getIdentity: () => 'only',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    const window = notifiedCalls([thing.declared, other.declared, singleton.declared])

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
    const chat = kind({
      kind: 'chat',
      getIdentity: (targetPath: string) => targetPath || 'new',
      getAddress: (state: { targetPath: string }) => state.targetPath || 'numen://chat/new',
      getTarget: () => ({ path: 'Focused.md' }),
    })
    const window = notifiedCalls([chat.declared])

    const started = await window.tabs.openTabOfKind('chat')
    const saved = await window.tabs.openTabOfKind('chat', 'numen://chat/saved')

    expect(await window.tabs.openTabOfKind('chat', 'numen://chat/new')).toBe(started)
    expect(await window.tabs.openTabOfKind('chat', 'numen://chat/saved')).toBe(saved)
    expect(await window.tabs.openTabOfKind('chat', 'Focused.md')).not.toBe(started)
  })

  it('is a tab of its own where another kind names one after the same thing', async () => {
    const thing = kind({ getIdentity: (targetPath: string) => targetPath })
    const other = kind({ kind: 'other', getIdentity: (targetPath: string) => targetPath })
    const window = notifiedCalls([thing.declared, other.declared])

    const one = await window.tabs.openTabOfKind('thing', 'Note.md')
    const another = await window.tabs.openTabOfKind('other', 'Note.md')

    expect(another).not.toBe(one)
    expect(window.tabs.getTab(one)?.kind.kind).toBe('thing')
    expect(window.tabs.getTab(another)?.kind.kind).toBe('other')
  })

  it('is a placeholder tab for a kind the window was never notified about', async () => {
    const window = notifiedCalls([kind().declared])

    const id = await window.tabs.openTabOfKind('nothing', 'One.md')

    expect(id).toBe('nothing:One.md')
    expect(onScreen(window.panes.layout.value)).toEqual([id])
    expect(window.tabs.getTab(id)?.kind.kind).toBe('nothing')
    expect(window.tabs.getTab(id)?.kind.getTitle?.(window.tabs.getTab(id)!.state)).toBe('One.md')
    expect(
      window.tabs.getTab(id)?.kind.address?.getOpenTab?.(window.tabs.getTab(id)!.state),
    ).toEqual({
      path: 'One.md',
    })
  })
})

describe('what a kind is given', () => {
  it('lets it open a tab of another kind, and put one it holds in front', async () => {
    const other = kind({ kind: 'other' })
    let handle: WindowHandle | null = null
    const thing = kind()
    const window = notifiedCalls([
      (provided: WindowHandle) => ((handle = provided), thing.one),
      other.declared,
    ])

    const openedTab = await handle!.openTab('other', 'Note.md')
    const mine = await window.tabs.openTabOfKind('thing')
    expect(window.handle.getFrontTab()?.id).toBe(mine)
    handle!.show(openedTab)

    expect(window.handle.getFrontTab()?.id).toBe(openedTab)
    expect(other.opened).toEqual(['Note.md'])
    expect(onScreen(window.panes.layout.value)).toContain(mine)
    expect(window.tabs.getTab(openedTab)).not.toBeNull()
    expect(handle!.listTabs('other')).toStrictEqual([
      { id: openedTab, state: { targetPath: 'Note.md', title: 'Note.md' } },
    ])
  })
})

describe('a tab that closes', () => {
  it('releases what it retained', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(window.panes.closeTab(id)).toBe(true)
    expect(thing.closedPaths).toEqual(['Note.md'])
    expect(window.tabs.getTab(id)).toBeNull()
  })

  it('says it went, for an identity the window does not hold', () => {
    const window = notifiedCalls([kind().declared])

    expect(window.panes.closeTab('gone')).toBe(true)
  })

  it('keeps its position while its kind has something to finish', async () => {
    const pendingKind = kind({ isKept: true })
    const window = notifiedCalls([pendingKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    const hold = vi.fn()

    expect(window.panes.closeTab(id)).toBe(false)
    expect(window.panes.closeTab(id, hold)).toBe(false)
    expect(hold).toHaveBeenCalledOnce()
    expect(window.tabs.getTab(id)?.state).toBeTruthy()
    expect(onScreen(window.panes.layout.value)).toContain(id)
  })

  it('closes when the kind that took it says it is done', async () => {
    const pendingKind = kind({ isKept: true })
    const window = notifiedCalls([pendingKind.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    window.panes.closeTab(id)

    window.handle.closeTab(id)

    expect(window.tabs.getTab(id)).toBeNull()
    expect(onScreen(window.panes.layout.value)).not.toContain(id)
  })
})

describe('a tab release from outside', () => {
  it('releases what it retained and arrives off the screen', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.closeTab(id)

    expect(thing.closedPaths).toEqual(['Note.md'])
    expect(window.tabs.getTab(id)).toBeNull()
    expect(onScreen(window.panes.layout.value)).not.toContain(id)
  })
})

describe('the tab now on screen', () => {
  it('is notified, so its contents have room to measure', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    window.panes.onTabShown(id)

    expect(thing.inspected).toEqual(['Note.md'])
  })

  it('is nothing to a window that no longer holds it', () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])

    window.panes.onTabShown('gone')

    expect(thing.inspected).toEqual([])
  })
})

describe('the tab the person is looking at', () => {
  it('is the one showing in the pane in front, with its kind and its contents', async () => {
    const thing = kind()
    const window = notifiedCalls([thing.declared])
    await window.tabs.openTabOfKind('thing', 'One.md')
    const two = await window.tabs.openTabOfKind('thing', 'Two.md')

    expect(window.handle.getFrontTab()).toEqual({
      id: two,
      kind: 'thing',
      state: { targetPath: 'Two.md', title: 'Two.md' },
    })
  })

  it('is the tab of the pane in front, whichever pane reported itself last', async () => {
    const thing = kind()
    const other = kind({ kind: 'other' })
    const window = notifiedCalls([thing.declared, other.declared])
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
    const thing = kind()
    const window = notifiedCalls([thing.declared])
    const id = await window.tabs.openTabOfKind('thing', 'Note.md')
    window.panes.closeTab(id, () => undefined)

    expect(window.handle.getFrontTab()).toEqual({ id, kind: null, state: null })
  })

  it('is nothing while the pane in front holds no tab', () => {
    const window = notifiedCalls([kind().declared])

    expect(window.handle.getFrontTab()).toBeNull()
  })
})

describe('a key struck on the window', () => {
  /** A kind whose tabs take the arrows and record what they were struck with. */
  const readTabs = () => {
    const took: string[] = []
    return {
      took,
      one: kind({
        onKeyPress: (state: { targetPath: string }, event: KeyboardEvent) => {
          if (!event.key.startsWith('Arrow')) return false
          took.push(`${state.targetPath} ${event.key}`)
          return true
        },
      }),
    }
  }

  const createKeyEvent = (key: string) => new KeyboardEvent('keydown', { key })

  it('routes to the tab of the pane the person is in, and to no other', async () => {
    // Two panes render at once, so a tab that listened on its own would cause both
    // to respond to the same key.
    const readItem = readTabs()
    const window = notifiedCalls([readItem.one.declared])
    const one = await window.tabs.openTabOfKind('thing', 'One.epub')
    await window.handle.openTabAdjacent('thing', 'Two.epub')
    window.panes.show(one)

    expect(window.panes.onKeyPress(createKeyEvent('ArrowRight'))).toBe(true)

    expect(readItem.took).toStrictEqual(['One.epub ArrowRight'])
  })

  it('routes to the other pane once the person is in it', async () => {
    const readItem = readTabs()
    const window = notifiedCalls([readItem.one.declared])
    await window.tabs.openTabOfKind('thing', 'One.epub')
    const two = await window.handle.openTabAdjacent('thing', 'Two.epub')
    window.panes.show(two)

    window.panes.onKeyPress(createKeyEvent('ArrowLeft'))

    expect(readItem.took).toStrictEqual(['Two.epub ArrowLeft'])
  })

  it('is left alone where the tab in front does not read it', async () => {
    const readItem = readTabs()
    const window = notifiedCalls([readItem.one.declared])
    await window.tabs.openTabOfKind('thing', 'One.epub')

    expect(window.panes.onKeyPress(createKeyEvent('k'))).toBe(false)
    expect(readItem.took).toStrictEqual([])
  })

  it('is left alone where the kind in front reads no key at all', async () => {
    const one = kind().one
    const bare: AnyTabKind = {
      kind: one.kind,
      open: one.open,
      pane: one.pane,
      ...(one.getTitle ? { getTitle: one.getTitle } : {}),
    }
    const window = notifiedCalls([() => bare])
    await window.tabs.openTabOfKind('thing', 'One.md')

    expect(window.panes.onKeyPress(createKeyEvent('ArrowRight'))).toBe(false)
  })

  it('is left alone while the pane in front holds no tab', () => {
    const window = notifiedCalls([readTabs().one.declared])

    expect(window.panes.onKeyPress(createKeyEvent('ArrowRight'))).toBe(false)
  })
})
