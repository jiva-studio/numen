import { describe, expect, it } from 'vitest'
import { effectScope, onScopeDispose } from 'vue'
import { getPanes } from '@numen/workbench'
import { ReportedError } from '@numen/result'
import type { AnyTabKind } from '../lib/kinds'
import { createTestTabs, NO_TAB_KIND_PLUGINS } from '@/testing/tabs'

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

const pagedKind = (pluginId = 'viewer.plugin'): AnyTabKind => ({
  kind: 'paged',
  pluginId,
  open: (targetPath: string, _id: string, saved?: unknown) => ({
    targetPath,
    page: (saved as { page?: number } | undefined)?.page ?? 1,
  }),
  pane: {},
  address: {
    getState: (state: { page: number }) => ({ page: state.page }),
    getOpenTab: (state: { targetPath: string }) => ({ path: state.targetPath }),
    getIdentity: (targetPath: string) => targetPath,
  },
})

describe('the tabs the core kept', () => {
  it('open again under their ids with the state their kind saved, the front one in front', async () => {
    const window = createTestTabs()
    const disposedIds: string[] = []
    window.kinds.registerKind({
      ...pagedKind(),
      open: (targetPath: string, id: string, saved?: unknown) => {
        onScopeDispose(() => disposedIds.push(id))
        return {
          targetPath,
          page: (saved as { page?: number } | undefined)?.page ?? 1,
        }
      },
    })
    window.kinds.registerKind({
      ...pagedKind('aside.plugin'),
      kind: 'aside-kind',
      display: { placement: { pane: 'aside', order: 0 } },
    })

    const alreadyOpen = await window.tabs.openTabOfKind('paged', 'existing.bin')
    ;(window.handle.getTabState('paged', alreadyOpen) as { page: number }).page = 99

    const parent = effectScope()
    parent.run(() => {
      window.restored.restoreTabs(
        [
          { id: alreadyOpen, kind: 'paged', path: 'existing.bin', saved: { page: 1 } },
          { id: 'paged:a.bin', kind: 'paged', path: 'a.bin', saved: { page: 4 } },
          { id: 'paged:b.bin', kind: 'paged', path: 'b.bin' },
          { id: 'aside-kind:s.bin', kind: 'aside-kind', path: 's.bin' },
        ],
        'paged:a.bin',
      )
    })
    parent.stop()
    expect(disposedIds).toStrictEqual([])

    expect(window.handle.getTabState('paged', alreadyOpen)).toMatchObject({ page: 99 })
    expect(window.handle.getTabState('paged', 'paged:a.bin')).toMatchObject({ page: 4 })
    expect(window.handle.getTabState('paged', 'paged:b.bin')).toMatchObject({ page: 1 })
    expect(window.handle.getFrontTab()?.id).toBe('paged:a.bin')
    expect(getPanes(window.panes.layout.value.root).map((p) => [p.id, p.tabs])).toStrictEqual([
      ['main', [alreadyOpen, 'paged:a.bin', 'paged:b.bin']],
      ['aside', ['aside-kind:s.bin']],
    ])

    window.panes.closeTab('paged:a.bin')
    expect(disposedIds).toStrictEqual(['paged:a.bin'])
  })

  it('open as placeholders that keep the saved state where no plugin registers the kind', () => {
    const window = createTestTabs()

    window.restored.restoreTabs(
      [
        {
          id: 'paged:a.bin',
          kind: 'paged',
          path: '',
          title: 'Saved Title',
          saved: { page: 4 },
        },
      ],
      'nonexistent-id',
    )

    const one = window.tabs.getTab('paged:a.bin')
    expect(one?.kind.address?.getState?.(one.state)).toStrictEqual({ page: 4 })
    expect(window.tabs.tabs.value[0]?.title).toBe('Saved Title')
    expect(getPanes(window.panes.layout.value.root).map((p) => p.tabs)).toStrictEqual([
      ['paged:a.bin'],
    ])
  })
})

describe('the tabs of a plugin that stops', () => {
  it('turn into placeholders that keep the state, and back once the kind is registered again', () => {
    const window = createTestTabs()
    const disposed: string[] = []
    const destroyed: string[] = []
    const closed: string[] = []
    const makeKind = (withDestroy: boolean): AnyTabKind => ({
      ...pagedKind(),
      open: (targetPath: string, id: string, saved?: unknown) => {
        onScopeDispose(() => disposed.push(`open:${id}`))
        return {
          targetPath,
          page: (saved as { page?: number } | undefined)?.page ?? 1,
        }
      },
      events: withDestroy
        ? { onDestroy: (_s: unknown, id: string) => destroyed.push(id) }
        : { onClose: (_s: unknown, id: string) => (closed.push(id), true) },
    })

    const unregister = window.kinds.registerKind(makeKind(true))
    window.restored.restoreTabs(
      [
        { id: 'paged:a.bin', kind: 'paged', path: 'a.bin', saved: { page: 4 } },
        { id: 'other:b.bin', kind: 'other', path: 'b.bin', saved: { page: 2 } },
      ],
      '',
    )

    const parent = effectScope()
    parent.run(() => {
      window.kinds.closeTabsOfPlugin('viewer.plugin')
    })
    parent.stop()

    expect(destroyed).toStrictEqual(['paged:a.bin'])
    expect(disposed).toStrictEqual(['open:paged:a.bin'])
    unregister()
    const placeholder = window.tabs.getTab('paged:a.bin')
    expect(placeholder?.kind.pluginId).toBeUndefined()
    expect(placeholder?.kind.address?.getState?.(placeholder.state)).toStrictEqual({ page: 4 })

    // Re-registering `paged` reopens `paged:a.bin`, leaves `other:b.bin` as placeholder, and leaves active tabs alone
    const parentReopen = effectScope()
    parentReopen.run(() => {
      window.kinds.registerKind(makeKind(false))
    })
    parentReopen.stop()
    expect(disposed).toStrictEqual(['open:paged:a.bin'])
    expect(window.handle.getTabState('paged', 'paged:a.bin')).toMatchObject({ page: 4 })
    expect(window.tabs.getTab('other:b.bin')?.kind.pluginId).toBeUndefined()

    // Registering `paged` again while it is registered is refused and leaves `paged:a.bin` alone
    expect(() => window.kinds.registerKind(makeKind(false))).toThrowError('is registered already')
    expect(disposed).toStrictEqual(['open:paged:a.bin'])

    // Closing plugin when kind defines only onClose calls onClose
    window.kinds.closeTabsOfPlugin('viewer.plugin')
    expect(closed).toStrictEqual(['paged:a.bin'])

    // Releasing the placeholder stops its scope
    window.panes.closeTab('paged:a.bin')
  })

  it('leaves the tabs of other plugins as they are', async () => {
    const window = createTestTabs()
    window.kinds.registerKind(pagedKind('other.plugin'))
    window.kinds.registerKind({
      kind: 'bare-plugin',
      pluginId: 'bare.plugin',
      open: () => ({}),
      pane: {},
    })
    window.restored.restoreTabs([{ id: 'paged:a.bin', kind: 'paged', path: 'a.bin' }], '')
    const bareId = await window.tabs.openTabOfKind('bare-plugin')

    window.kinds.closeTabsOfPlugin('viewer.plugin')
    expect(window.tabs.getTab('paged:a.bin')?.kind.pluginId).toBe('other.plugin')

    window.kinds.closeTabsOfPlugin('bare.plugin')
    expect(window.tabs.getTab(bareId)?.kind.pluginId).toBeUndefined()
  })
})

describe('a saved tab whose kind fails to open it', () => {
  it('opens as a placeholder that keeps the saved state, and the other tabs open as usual', () => {
    const window = createTestTabs()
    const disposedOnFail: string[] = []
    window.kinds.registerKind({
      ...pagedKind(),
      open: (targetPath: string, id: string) => {
        onScopeDispose(() => disposedOnFail.push(id))
        if (targetPath === 'dir/bad.bin') throw new ReportedError('cannot read bad.bin')
        if (targetPath === '') throw 'string failure'
        return { targetPath, page: 1 }
      },
    })

    const parent = effectScope()
    parent.run(() => {
      window.restored.restoreTabs(
        [
          { id: 'paged:a.bin', kind: 'paged', path: 'a.bin' },
          { id: 'paged:bad.bin', kind: 'paged', path: 'dir/bad.bin', saved: { page: 7 } },
          {
            id: 'paged:titled.bin',
            kind: 'paged',
            path: 'dir/bad.bin',
            title: 'Custom Title',
          },
          { id: 'paged:empty', kind: 'paged', path: '' },
          { id: 'paged:c.bin', kind: 'paged', path: 'c.bin' },
        ],
        'paged:c.bin',
      )
    })
    parent.stop()

    expect(disposedOnFail).toStrictEqual(['paged:bad.bin', 'paged:titled.bin', 'paged:empty'])
    expect(window.tabs.tabs.value.map((one) => [one.id, one.title])).toStrictEqual([
      ['paged:a.bin', ''],
      ['paged:bad.bin', 'bad.bin'],
      ['paged:titled.bin', 'Custom Title'],
      ['paged:empty', 'paged'],
      ['paged:c.bin', ''],
    ])
    expect(window.handle.getTabState('paged', 'paged:c.bin')).toMatchObject({ page: 1 })
    const failed = window.tabs.getTab('paged:bad.bin')
    expect(failed?.state).toMatchObject({ message: 'cannot read bad.bin' })
    expect(failed?.kind.address?.getState?.(failed.state)).toStrictEqual({ page: 7 })
    expect(failed?.kind.address?.getOpenTab?.(failed.state)).toStrictEqual({ path: 'dir/bad.bin' })
    expect(failed?.kind.address?.getIdentity?.('dir/bad.bin')).toBe('dir/bad.bin')
    expect(window.tabs.getTab('paged:empty')?.state).toMatchObject({
      message: 'Numen is not responding; retrying',
    })
    expect(window.handle.getFrontTab()?.id).toBe('paged:c.bin')
  })
})

describe('openSavedTab', () => {
  it('opens the tab with its id and saved state as the active tab', async () => {
    const window = createTestTabs()
    window.kinds.registerKind(pagedKind())
    await window.tabs.openTabOfKind('paged', 'existing.bin')

    window.restored.openSavedTab({
      id: 'paged:a.bin',
      kind: 'paged',
      path: 'a.bin',
      saved: { page: 4 },
    })

    expect(window.handle.getTabState('paged', 'paged:a.bin')).toMatchObject({ page: 4 })
    expect(window.handle.getFrontTab()?.id).toBe('paged:a.bin')
  })

  it('activates an open tab with the same id without opening it again', async () => {
    const window = createTestTabs()
    window.kinds.registerKind(pagedKind())
    const id = await window.tabs.openTabOfKind('paged', 'a.bin')
    ;(window.handle.getTabState('paged', id) as { page: number }).page = 7
    await window.tabs.openTabOfKind('paged', 'b.bin')

    window.restored.openSavedTab({ id, kind: 'paged', path: 'a.bin', saved: { page: 4 } })

    expect(window.handle.getTabState('paged', id)).toMatchObject({ page: 7 })
    expect(window.handle.getFrontTab()?.id).toBe(id)
  })
})

describe('a tab of a kind whose plugin has not started', () => {
  it('starts the plugin of the kind, and becomes a tab of the kind once the plugin registers it', async () => {
    const started: string[] = []
    const window = createTestTabs({
      ...NO_TAB_KIND_PLUGINS,
      startKindPlugin: (one) => started.push(one),
    })
    const id = await window.tabs.openTabOfKind('thing', 'One.md')

    expect(started).toStrictEqual(['thing'])
    const thing = kind()
    window.kinds.registerKind(thing.one)

    expect(window.tabs.getTab(id)?.kind).toBe(thing.one)
    expect(thing.opened).toStrictEqual(['One.md'])
  })

  it('starts nothing for a kind the window holds', async () => {
    const started: string[] = []
    const window = createTestTabs({
      ...NO_TAB_KIND_PLUGINS,
      startKindPlugin: (one) => started.push(one),
    })
    window.kinds.registerKind(kind().one)

    await window.tabs.openTabOfKind('thing', 'One.md')

    expect(started).toStrictEqual([])
  })
})
