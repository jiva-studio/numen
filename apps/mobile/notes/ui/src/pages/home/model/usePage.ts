import { computed, ref, shallowRef } from 'vue'
import { reportFailure } from '@numen/ui'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import type { HomePage } from '../lib/home'

const RECENT_KEPT = 20
const FRESH_MS = 2000

function readRecent(storage: Storage | null, key: string): readonly string[] {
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
 * opened goes to the front of the recent ones, which `storage` keeps per vault across restarts; a note made is put
 * there too, and stays `fresh` for a moment so the list can mark it.
 */
export function usePage(
  vaultId: string,
  timer: Timer = browserTimer,
  storage: Storage | null = globalThis.localStorage,
) {
  const key = `numen.recent.${vaultId}`
  const page = shallowRef<HomePage | null>(null)
  const shown = shallowRef<HomePage | null>(null)
  const recent = ref<readonly string[]>(readRecent(storage, key))
  const fresh = ref('')
  let freshTimer: number | null = null

  const remember = (path: string): void => {
    recent.value = [path, ...recent.value.filter((one) => one !== path)].slice(0, RECENT_KEPT)
    try {
      storage?.setItem(key, JSON.stringify(recent.value))
    } catch (error) {
      reportFailure(error)
    }
  }

  return {
    page,
    shown,
    recent,
    fresh,
    layer: computed(() => (page.value === null ? 'views' : 'page')),
    open: (next: HomePage): void => {
      page.value = next
      shown.value = next
      if (next.kind === 'note') remember(next.path)
    },
    /** Puts a note just made at the front of the recent ones and marks it fresh for a moment. */
    add: (path: string): void => {
      remember(path)
      fresh.value = path
      if (freshTimer !== null) timer.stop(freshTimer)
      freshTimer = timer.start(() => {
        fresh.value = ''
        freshTimer = null
      }, FRESH_MS)
    },
    back: (): void => {
      page.value = null
    },
  }
}
