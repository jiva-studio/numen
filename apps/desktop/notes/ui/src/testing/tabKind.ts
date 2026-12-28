/** A kind of tab created for a test: the window's behavior toward a kind is all a real kind can rely on. */
import { getPanes, type Workspace } from '@numen/workbench'
import type { AnyTabKind, WindowHandle } from '@/entities/tab'
import { createTestTabs } from './tabs'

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
  onDiscard: 'events',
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
    const group = PART_OF_HOOK[name as keyof Hooks]
    parts[group] ??= {}
    parts[group][name] = hook as object
  }
  return parts as Pick<AnyTabKind, 'display' | 'events' | 'address'>
}

/** A kind of tab made for a test, with a record of what the window called on it. */
export const createKind = ({
  isKept = false,
  ...options
}: KindOptions & { isKept?: boolean } = {}) => {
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
        return Promise.resolve(!isKept)
      },
      onShow: (state: { targetPath: string }) => {
        observed.push(state.targetPath)
      },
      ...hooks,
    }),
  }
  return { declared: () => one, one, opened: openedTab, closedPaths, inspected: observed }
}

/** The tabs of a window that holds the kinds given. */
export const createTabsOfKinds = (declared: readonly ((handle: WindowHandle) => AnyTabKind)[]) => {
  const window = createTestTabs()
  window.kinds.registerKinds(declared.map((one) => one(window.handle)))
  return window
}

/** Every tab of a layout, pane by pane. */
export const getTabsOnScreen = (layout: Workspace) =>
  getPanes(layout.root).flatMap((pane) => pane.tabs)
