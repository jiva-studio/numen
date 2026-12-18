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

  const isDictationOpen = computed(
    () => page.value?.kind === 'sync' && page.value.section === 'dictation',
  )

  return {
    page,
    shown,
    layer: computed(() => (page.value === null ? 'views' : 'page')),
    open,
    openSearchSettings: (): void => open({ kind: 'search-settings', fromSettings: true }),
    dictation: {
      isOpen: isDictationOpen,
      open: (): void => open({ kind: 'sync', section: 'dictation' }),
    },
    back: (): void => {
      if (
        isDictationOpen.value ||
        (page.value?.kind === 'search-settings' && page.value.fromSettings)
      ) {
        open({ kind: 'sync' })
        return
      }
      page.value = null
    },
  }
}
