/**
 * The kinds a window can open: how they are registered and found, the tabs of a plugin whose kind
 * goes away, and the files a kind creates.
 */
import { computed, type Component } from 'vue'
import type { Result } from '@numen/result'
import type { AnyTabKind } from '../lib/kinds'
import { createPlaceholders } from './tabOperations'
import type { TabStore } from './tabStore'

export function useTabKinds(store: TabStore) {
  const { byKind } = store
  const placeholders = createPlaceholders(store)
  const kinds = computed(() => [...byKind.value.values()])

  const requireFree = (registered: ReadonlyMap<string, AnyTabKind>, kind: AnyTabKind): void => {
    const holder = registered.get(kind.kind)
    if (!holder) return
    throw new Error(
      `The tab kind "${kind.kind}" is registered already${holder.pluginId ? ` by plugin "${holder.pluginId}"` : ''}`,
    )
  }
  const registerKinds = (declared: readonly AnyTabKind[]) => {
    const registered = new Map(byKind.value)
    for (const one of declared) {
      requireFree(registered, one)
      registered.set(one.kind, one)
    }
    byKind.value = registered
  }
  const registerKind = (kind: AnyTabKind): (() => void) => {
    requireFree(byKind.value, kind)
    byKind.value = new Map(byKind.value).set(kind.kind, kind)
    const unregister = () => {
      if (byKind.value.get(kind.kind) !== kind) return
      const registered = new Map(byKind.value)
      registered.delete(kind.kind)
      byKind.value = registered
    }
    try {
      placeholders.reopenTabsOf(kind)
    } catch (error) {
      unregister()
      throw error
    }
    return unregister
  }
  /** The icon a kind draws its tabs with, and nothing for a kind that is not registered or has none. */
  const findKindIcon = (kind: string): Component | undefined =>
    byKind.value.get(kind)?.display?.icon
  const hasKind = (kind: string): boolean => byKind.value.has(kind)
  /** The first kind registered that answers yes, and nothing where none does. */
  const findKind = (isWanted: (kind: AnyTabKind) => boolean): AnyTabKind | undefined =>
    kinds.value.find(isWanted)
  /** Creates a file with the named kind, which edits it; undefined when no kind has that name. */
  const createFileOfKind = (
    kind: string,
    folder: string,
    name: string,
  ): Promise<Result<{ path: string }, string>> | undefined =>
    byKind.value.get(kind)?.address?.createFile?.(folder, name)

  return {
    registerKinds,
    registerKind,
    hasKind,
    findKindIcon,
    findKind,
    closeTabsOfPlugin: placeholders.closeTabsOfPlugin,
    createFileOfKind,
  }
}
