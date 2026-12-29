/**
 * The page of a plugin tab kind over the views. Its tab is opened as the page is opened and outlives the pages opened
 * over it, so the page is drawn again as it was left, and it is closed once another page follows it.
 */
import { computed, markRaw, watch } from 'vue'
import type { AnyTabKind } from '@numen/plugin-host'
import { usePluginTab } from '@/features/plugin-tab'
import type { HomePage } from '../lib/home'
import type { useNavigationStack } from './useNavigationStack'

interface PluginPageDeps {
  readonly pages: ReturnType<typeof useNavigationStack>
  readonly kinds: () => readonly AnyTabKind[]
  readonly requested: () => { readonly tab: string } | null | undefined
}

const isTabPage = (page: HomePage | null): page is Extract<HomePage, { kind: 'tab' }> =>
  page?.kind === 'tab'

export function usePluginPage({ pages, kinds, requested }: PluginPageDeps) {
  const page = computed(() => {
    const open = pages.stack.screens.value.find(isTabPage)
    if (open) return open
    return isTabPage(pages.shown.value) ? pages.shown.value : null
  })
  const kind = computed(() => kinds().find((one) => one.kind === page.value?.tab) ?? null)
  const { state } = usePluginTab(kind, () => (page.value ? '' : null), null, page)

  watch(requested, (asked) => {
    if (asked) pages.stack.push({ kind: 'tab', tab: asked.tab })
  })

  return computed(() =>
    kind.value && state.value ? { pane: markRaw(kind.value.pane), state: state.value } : null,
  )
}
