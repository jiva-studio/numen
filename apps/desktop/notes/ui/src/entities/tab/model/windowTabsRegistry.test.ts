import { describe, expect, it, vi } from 'vitest'
import { onScopeDispose } from 'vue'
import { getPanes, findPane } from '@numen/workbench'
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

describe('the registration of a kind', () => {
  it('is removed by its own disposer', async () => {
    const window = createTestTabs()
    const dispose = window.kinds.registerKind(kind().one)

    dispose()

    const id = await window.tabs.createTab('thing', 'a')
    expect(window.tabs.getTab(id)?.state).toMatchObject({ kind: 'thing', targetPath: 'a' })
  })

  it('is refused for a kind another registration holds, which keeps its kind', async () => {
    const window = createTestTabs()
    const first = { ...kind().one, pluginId: 'md.numen.first' }
    const second = { ...kind().one, pluginId: 'md.numen.second' }
    window.kinds.registerKind(first)

    expect(() => window.kinds.registerKind(second)).toThrowError(
      'The tab kind "thing" is registered already by plugin "md.numen.first"',
    )

    const id = await window.tabs.createTab('thing', 'a')
    expect(window.tabs.getTab(id)?.kind).toBe(first)
  })

  it('is refused in a list of kinds that names a kind twice, and registers none of them', () => {
    const window = createTestTabs()

    expect(() => window.kinds.registerKinds([kind().one, kind().one])).toThrowError(
      /^The tab kind "thing" is registered already$/,
    )

    expect(window.kinds.hasKind('thing')).toBe(false)
  })

  it('is free again after the disposer of the registration runs', () => {
    const window = createTestTabs()
    const disposeFirst = window.kinds.registerKind(kind().one)
    disposeFirst()

    const second = kind().one
    expect(() => window.kinds.registerKind(second)).not.toThrow()
    disposeFirst()
    expect(window.kinds.hasKind('thing')).toBe(true)
  })

  it('names the plugin of the kind of a tab', async () => {
    const window = createTestTabs()
    window.kinds.registerKind({ ...kind().one, kind: 'reader:x', pluginId: 'md.numen.x' })

    const id = await window.tabs.createTab('reader:x', 'a.x')

    expect(window.tabs.getTab(id)?.kind.pluginId).toBe('md.numen.x')
  })
})

describe('a tab of a kind that is not registered', () => {
  it('opens on a restore without throwing and lists itself under the missing kind', async () => {
    const window = createTestTabs()

    const id = await window.tabs.createTab('reader:viewer', '/a.bin')

    expect(id).toBe('reader:viewer:/a.bin')
    expect(window.tabs.tabs.value).toEqual([{ id, title: 'a.bin' }])
  })

  it('does not stop the kind being registered and opened later', async () => {
    const window = createTestTabs()
    const missing = await window.tabs.createTab('thing', 'a')
    const thing = kind()
    window.kinds.registerKind(thing.one)

    const openedTab = await window.tabs.createTab('thing', 'b')

    expect(openedTab).not.toBe(missing)
    expect(window.tabs.getTab(openedTab)?.state).toEqual({ targetPath: 'b', title: 'b' })
  })
})

describe('the identity a kind is given as its tab opens', () => {
  it('is the one the window files the tab under', async () => {
    const provided: string[] = []
    const thing = kind({
      open: (targetPath: string, id: string) => {
        provided.push(id)
        return { targetPath, title: targetPath }
      },
    })
    const window = createTestTabs()
    window.kinds.registerKinds([thing.one])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md')

    expect(provided).toEqual([id])
  })

  it('reuses a tab id from another window when one is given', async () => {
    const provided: string[] = []
    const thing = kind({
      open: (targetPath: string, id: string) => {
        provided.push(id)
        return { targetPath, title: targetPath }
      },
    })
    const window = createTestTabs()
    window.kinds.registerKinds([thing.one])

    const id = await window.tabs.openTabOfKind('thing', 'Note.md', 'thing:4f1c')

    expect(id).toBe('thing:4f1c')
    expect(provided).toEqual(['thing:4f1c'])
    expect(onScreen(window.panes.layout.value)).toContain('thing:4f1c')
  })
})

describe('the kinds the window holds', () => {
  it('are the ones registered, and a kind removed is no longer listed', () => {
    const window = createTestTabs()
    const release = window.kinds.registerKind(kind().one)

    expect(window.kinds.hasKind('thing')).toBe(true)
    expect(window.kinds.hasKind('other')).toBe(false)
    release()
    expect(window.kinds.hasKind('thing')).toBe(false)
  })
  it('finds the first registered that answers, and none where none does', () => {
    const window = createTestTabs()
    window.kinds.registerKind(kind().one)
    window.kinds.registerKind(kind({ kind: 'chat', receiveText: vi.fn() }).one)

    expect(window.kinds.findKind((one) => one.events?.receiveText !== undefined)?.kind).toBe('chat')
    expect(window.kinds.findKind((one) => one.display?.isTool === true)).toBeUndefined()
  })
})

describe('a window opened with nothing to restore', () => {
  const placedTab = (name: string, pane: 'main' | 'aside', order: number) =>
    kind({ kind: name, placement: { pane, order } }).one

  it('opens one tab of every placed kind, in the pane and the order each declares', async () => {
    const window = createTestTabs()
    const bareOne = kind({ kind: 'bare' }).one
    const withoutDisplay: AnyTabKind = {
      kind: bareOne.kind,
      open: bareOne.open,
      pane: bareOne.pane,
      ...(bareOne.getTitle ? { getTitle: bareOne.getTitle } : {}),
    }
    window.kinds.registerKinds([
      placedTab('files', 'aside', 1),
      kind({ kind: 'unplaced' }).one,
      withoutDisplay,
      placedTab('agent', 'aside', 0),
      placedTab('plex', 'main', 0),
    ])

    await window.restored.openPlacedTabs(() => {
      throw new Error('no placed tab fails here')
    })

    const panes = getPanes(window.panes.layout.value.root)
    expect(panes.map((one) => [one.id, one.tabs.map((id) => id.split(':')[0])])).toStrictEqual([
      ['main', ['plex']],
      ['aside', ['agent', 'files']],
    ])
    expect(window.tabs.tabs.value.map((tab) => tab.id.split(':')[0])).toStrictEqual([
      'plex',
      'agent',
      'files',
    ])
  })

  it('keeps a tab the person opened before the placed tabs were laid out, in front', async () => {
    const window = createTestTabs()
    window.kinds.registerKinds([
      {
        ...placedTab('plex', 'main', 0),
        address: { getIdentity: () => 'main' },
      },
      placedTab('agent', 'aside', 0),
      kind({ kind: 'settings' }).one,
    ])
    // Opening a placed singleton before openPlacedTabs does not duplicate it
    await window.tabs.openTabOfKind('plex')
    const ghost = await window.tabs.openTabOfKind('settings')
    window.panes.closeTab(ghost, () => undefined)
    const early = await window.tabs.openTabOfKind('settings')

    await window.restored.openPlacedTabs(() => {
      throw new Error('no placed tab fails here')
    })

    const [main, aside] = getPanes(window.panes.layout.value.root)
    expect(main?.tabs.map((id) => id.split(':')[0])).toStrictEqual(['plex', 'settings'])
    expect(main?.tabs).not.toContain(ghost)
    expect(main?.active).toBe(early)
    expect(aside?.tabs.map((id) => id.split(':')[0])).toStrictEqual(['agent'])
  })

  it('gives the whole window to the aside kinds where no kind is placed in the main pane', async () => {
    const window = createTestTabs()
    window.kinds.registerKinds([placedTab('agent', 'aside', 0)])

    await window.restored.openPlacedTabs(() => {
      throw new Error('no placed tab fails here')
    })

    expect(getPanes(window.panes.layout.value.root).map((one) => one.id)).toStrictEqual(['main'])
    expect(onScreen(window.panes.layout.value).map((id) => id.split(':')[0])).toStrictEqual([
      'agent',
    ])
  })
})

describe('a placed kind whose tab fails to open', () => {
  it('is notified, left out of the layout, and releases what it started', async () => {
    const failure = new Error('the plugin is gone')
    const stoppedTabs: string[] = []
    const window = createTestTabs()
    window.kinds.registerKinds([
      kind({ kind: 'agent', placement: { pane: 'aside', order: 0 } }).one,
      kind({
        kind: 'plex',
        placement: { pane: 'main', order: 0 },
        open: () => {
          onScopeDispose(() => stoppedTabs.push('plex'))
          throw failure
        },
      }).one,
    ])
    const notifiedCalls: [string, unknown][] = []

    await window.restored.openPlacedTabs((name, error) => notifiedCalls.push([name, error]))

    expect(notifiedCalls).toStrictEqual([['plex', failure]])
    expect(stoppedTabs).toStrictEqual(['plex'])
    expect(onScreen(window.panes.layout.value).map((id) => id.split(':')[0])).toStrictEqual([
      'agent',
    ])
    expect(window.tabs.tabs.value.map((tab) => tab.id.split(':')[0])).toStrictEqual(['agent'])
  })
})

describe('a tab of a kind moved to a path', () => {
  /** A kind whose tabs have a path and move when requested. */
  const navigations: string[] = []
  const walker = (name = 'walker') =>
    kind({
      kind: name,
      open: (targetPath: string) => ({ targetPath, title: targetPath }),
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
      navigate: (state: { targetPath: string; title: string }, path: string, query: string) => {
        navigations.push(`${path}:${query}`)
        state.targetPath = path
      },
    })

  it('is the one the person was last in, put in front', async () => {
    navigations.length = 0
    const one = walker()
    const window = createTestTabs()
    window.kinds.registerKinds([one.one, kind().one])
    const zero = await window.tabs.openTabOfKind('walker', 'Zero.md')
    const first = await window.tabs.openTabOfKind('walker', 'One.md')
    const second = await window.tabs.openTabOfKind('walker', 'Two.md')
    window.panes.onTabShown(zero)
    window.panes.onTabShown(first)
    await window.tabs.openTabOfKind('thing', 'Else.md')

    const moved = await window.tabs.navigateTab('walker', 'Wanted.md')

    expect(moved).toBe(first)
    expect(navigations).toStrictEqual(['Wanted.md:'])
    expect(window.tabs.getTab(first)?.state).toMatchObject({ targetPath: 'Wanted.md' })
    expect(window.tabs.getTab(second)?.state).toMatchObject({ targetPath: 'Two.md' })
    expect(findPane(window.panes.layout.value.root, window.panes.layout.value.focus)?.active).toBe(
      first,
    )

    // Navigating a kind without a navigate callback still shows the tab
    expect(await window.tabs.navigateTab('thing', 'Other.md')).toBeDefined()
  })

  it('is a new one opened there where the window holds none', async () => {
    const window = createTestTabs()
    window.kinds.registerKinds([walker().one])

    const id = await window.tabs.navigateTab('walker', 'Wanted.md')

    expect(window.tabs.getTab(id)?.state).toMatchObject({ targetPath: 'Wanted.md' })
  })
})

describe('the tabs standing on a path that went', () => {
  it('move to another, every one of a kind that navigates, and no other', async () => {
    const window = createTestTabs()
    const receivedQueries: string[] = []
    const fixed = kind({
      kind: 'fixed',
      getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    })
    window.kinds.registerKinds([
      kind({
        kind: 'walker',
        getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
        navigate: (state: { targetPath: string }, path: string, query: string) => {
          receivedQueries.push(query)
          state.targetPath = path
        },
      }).one,
      fixed.one,
    ])
    const removed = await window.tabs.openTabOfKind('walker', 'Gone.md')
    const survivor = await window.tabs.openTabOfKind('walker', 'Elsewhere.md')
    const stationary = await window.tabs.openTabOfKind('fixed', 'Gone.md')

    await window.tabs.navigateTabsAt('Gone.md', 'Root.md')

    expect(receivedQueries).toStrictEqual([''])
    expect(window.tabs.getTab(removed)?.state).toMatchObject({ targetPath: 'Root.md' })
    expect(window.tabs.getTab(survivor)?.state).toMatchObject({ targetPath: 'Elsewhere.md' })
    expect(window.tabs.getTab(stationary)?.state).toMatchObject({ targetPath: 'Gone.md' })
  })
})

describe('a file made as the kind that edits it', () => {
  it('is requested of that kind, under the folder and the name given', async () => {
    const createdItem: string[][] = []
    const window = notifiedCalls([
      kind({
        createFile: async (folder, name) => {
          createdItem.push([folder, name])
          return { ok: true, value: { path: `${folder}/${name}.md` } }
        },
      }).declared,
    ])

    expect(await window.kinds.createFileOfKind('thing', 'dir', 'Name')).toStrictEqual({
      ok: true,
      value: { path: 'dir/Name.md' },
    })
    expect(createdItem).toStrictEqual([['dir', 'Name']])
  })

  it('is requested of nothing where the kind makes no file or is not registered', () => {
    const window = notifiedCalls([
      kind().declared,
      kind({ kind: 'addressed', getIdentity: (p) => p }).declared,
    ])

    expect(window.kinds.createFileOfKind('thing', 'dir', 'Name')).toBeUndefined()
    expect(window.kinds.createFileOfKind('addressed', 'dir', 'Name')).toBeUndefined()
    expect(window.kinds.createFileOfKind('nothing', 'dir', 'Name')).toBeUndefined()
  })
})
