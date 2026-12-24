import { computed, shallowRef, watch } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { createNavigationStack, type NavigationStack } from '@/shared/model/navigationStack'
import { isSamePage, renamePage, type HomePage } from '../lib/home'

/** The navigation stack of the app over the views, and the page shown there, which stays while the page slides away. */
export function useNavigationStack() {
  const stack = createNavigationStack<HomePage>(isSamePage)
  const shown = shallowRef<HomePage | null>(null)
  watch(
    stack.top,
    (page) => {
      if (page) shown.value = page
    },
    { flush: 'sync' },
  )

  return {
    stack,
    shown,
    layer: computed(() => (stack.top.value === null ? 'views' : 'page')),
    /** Keeps each page on its file, and a chat on the file it was opened from, under the new path after a rename. */
    followRenames: (event: VaultChangeEvent): void => {
      stack.update((page) => renamePage(page, event))
      shown.value = shown.value && renamePage(shown.value, event)
    },
  }
}

/** The same stack as the settings read it, by the names of their pages; `goBack` is the back of the whole app. */
export function useSettingsStack(
  stack: NavigationStack<HomePage>,
  goBack: () => void,
): NavigationStack<string> {
  const toPage = (page: string): HomePage => ({ kind: 'sync', page })
  return {
    top: computed(() => (stack.top.value?.kind === 'sync' ? stack.top.value.page : null)),
    depth: stack.depth,
    push: (page) => stack.push(toPage(page)),
    replace: (page) => stack.replace(toPage(page)),
    pop: stack.pop,
    back: goBack,
    onBack: stack.onBack,
  }
}
