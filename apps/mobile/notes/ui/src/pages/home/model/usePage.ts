import { computed, ref, shallowRef } from 'vue'
import type { HomePage } from '../lib/home'

const RECENT_KEPT = 20

function readRecent(storage: Storage | undefined, key: string): readonly string[] {
  try {
    const kept: unknown = JSON.parse(storage?.getItem(key) ?? '[]')
    return Array.isArray(kept)
      ? kept.filter((path): path is string => typeof path === 'string')
      : []
  } catch {
    return []
  }
}

/**
 * The page open over the views, and the page shown there, which stays while the page slides away. Each note
 * opened goes to the front of the recent ones, which `storage` keeps per vault across restarts.
 */
export function usePage(vaultId: string, storage: Storage | undefined = globalThis.localStorage) {
  const key = `numen.recent.${vaultId}`
  const page = shallowRef<HomePage | null>(null)
  const shown = shallowRef<HomePage | null>(null)
  const recent = ref<readonly string[]>(readRecent(storage, key))

  const open = (next: HomePage): void => {
    page.value = next
    shown.value = next
    if (next.kind !== 'note') return
    recent.value = [next.path, ...recent.value.filter((path) => path !== next.path)].slice(
      0,
      RECENT_KEPT,
    )
    try {
      storage?.setItem(key, JSON.stringify(recent.value))
    } catch {
      // A full or refused storage keeps the recent notes for this session only.
    }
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
