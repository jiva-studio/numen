import {
  effectScope,
  onBeforeUnmount,
  shallowRef,
  toValue,
  watch,
  type EffectScope,
  type MaybeRefOrGetter,
} from 'vue'
import type { AnyTabKind } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createNoteRow } from '@/entities/note'

interface OpenTab {
  readonly kind: AnyTabKind
  readonly id: string
  readonly state: object
  readonly scope: EffectScope
}

/**
 * One tab of `kind`, opened on `path` once it is known and moved to every next path but the one it says it shows,
 * `shownPath`. A path known to be empty, in a vault with no note, opens the tab on no note, which then says the vault
 * is empty. The tab is closed when the kind or `opening` changes and when the component is unmounted.
 */
export function usePluginTab(
  kind: MaybeRefOrGetter<AnyTabKind | null>,
  path: MaybeRefOrGetter<string | null>,
  shownPath: MaybeRefOrGetter<string | null> = null,
  opening: MaybeRefOrGetter<unknown> = null,
) {
  const tab = shallowRef<OpenTab | null>(null)
  const state = shallowRef<object | null>(null)
  let tabCount = 0

  const closeTab = (): void => {
    const open = tab.value
    if (open === null) return
    tab.value = null
    state.value = null
    runInBackground(
      Promise.resolve(open.kind.events?.onClose?.(open.state, open.id)),
      reportFailure,
    )
    open.kind.events?.onDestroy?.(open.state, open.id)
    open.scope.stop()
  }

  const openTab = (next: AnyTabKind, at: string): void => {
    tabCount += 1
    const id = `${next.kind}#${tabCount}`
    const scope = effectScope()
    try {
      const opened = scope.run(() => next.open(at, id)) as object
      tab.value = { kind: next, id, state: opened, scope }
      state.value = opened
    } catch (error) {
      scope.stop()
      throw error
    }
  }

  /** Says whether the open tab is of another kind than `next`, or was opened before the page was opened anew. */
  const isStale = (next: AnyTabKind | null, was: unknown, now: unknown): boolean =>
    tab.value !== null && (tab.value.kind !== next || (was !== undefined && was !== now))

  const moveTab = (open: OpenTab, to: string): void => {
    const moving = open.kind.address?.navigate?.(open.state, to, createNoteRow(to).title)
    runInBackground(Promise.resolve(moving), reportFailure)
  }

  watch(
    () => [toValue(kind), toValue(path), toValue(opening)] as const,
    ([nextKind, nextPath, nextOpening], previous) => {
      if (isStale(nextKind, previous?.[2], nextOpening)) closeTab()
      if (nextKind === null || nextPath === null) return
      const open = tab.value
      if (open === null) openTab(nextKind, nextPath)
      else if (nextPath && nextPath !== toValue(shownPath)) moveTab(open, nextPath)
    },
    { immediate: true },
  )

  onBeforeUnmount(closeTab)

  return { state }
}
