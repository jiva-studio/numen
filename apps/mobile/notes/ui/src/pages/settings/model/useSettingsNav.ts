/** The pages of the settings on the navigation stack of the app, which they change only while the settings are open. */
import { computed, onBeforeUnmount } from 'vue'
import type { NavigationStack } from '@/shared/model/navigationStack'

export function useSettingsNav(stack: NavigationStack<string>) {
  let isOpen = true
  const stops: (() => void)[] = []
  onBeforeUnmount(() => {
    isOpen = false
    for (const stop of stops) stop()
  })
  return {
    depth: stack.depth,
    page: computed(() => stack.top.value ?? 'root'),
    open: (page: string): void => {
      if (isOpen) stack.push(page)
    },
    /** Puts `page` in place of the page in front, so Back leads past it. */
    replace: (page: string): void => {
      if (isOpen) stack.replace(page)
    },
    back: (): void => {
      if (isOpen) stack.pop()
    },
    /** Calls `listener` each time the person goes back from a page of the settings, before the page is left. */
    onBack: (listener: () => void): void => {
      stops.push(stack.onBack(listener))
    },
  }
}

export type SettingsNav = ReturnType<typeof useSettingsNav>
