import { computed, shallowRef } from 'vue'
import type { HomePage } from '../lib/home'

/** The page open over the views, and the page shown there, which stays while the page slides away. */
export function usePage() {
  const page = shallowRef<HomePage | null>(null)
  const shown = shallowRef<HomePage | null>(null)

  function open(next: HomePage): void {
    page.value = next
    shown.value = next
  }

  return {
    page,
    shown,
    layer: computed(() => (page.value === null ? 'views' : 'page')),
    open,
    back: (): void => {
      page.value = null
    },
  }
}
