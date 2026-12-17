import { computed, ref, shallowRef } from 'vue'
import type { HomePage } from '../lib/home'

/**
 * The page open over the views, and the page shown there, which stays while the page slides away. Each note
 * opened goes to the front of the recent ones.
 */
export function usePage() {
  const page = shallowRef<HomePage | null>(null)
  const shown = shallowRef<HomePage | null>(null)
  const recent = ref<readonly string[]>([])

  const open = (next: HomePage): void => {
    page.value = next
    shown.value = next
    if (next.kind === 'note')
      recent.value = [next.path, ...recent.value.filter((path) => path !== next.path)]
  }

  return {
    page,
    shown,
    recent,
    layer: computed(() => (page.value === null ? 'views' : 'page')),
    open,
    back: (): void => {
      page.value = null
    },
  }
}
