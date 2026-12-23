import { computed, shallowRef } from 'vue'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { renamePage, type HomePage } from '../lib/home'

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
    /** Keeps the page on its file, and a chat on the file it was opened from, under the new path after a rename. */
    followRenames: (event: VaultChangeEvent): void => {
      page.value = page.value && renamePage(page.value, event)
      shown.value = shown.value && renamePage(shown.value, event)
    },
  }
}
