import { onScopeDispose, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '@/shared/api/devicePreferences'

/** Where the recent notes of each vault are kept across restarts. */
export type RecentStorage = DevicePreferences

const RECENT_KEPT = 20
const FRESH_MS = 2000

async function readRecent(storage: RecentStorage, key: string): Promise<readonly string[]> {
  try {
    const kept: unknown = JSON.parse((await storage.getItem(key)) ?? '[]')
    return Array.isArray(kept)
      ? kept.filter((path): path is string => typeof path === 'string')
      : []
  } catch {
    return []
  }
}

/**
 * The notes of the vault `vaultId` opened lately, the last first, which `storage` keeps across restarts. A note just
 * made goes first too and is `fresh` for a moment, so a list can mark it.
 */
export function useRecentNotes(vaultId: string, storage: RecentStorage, timer: Timer) {
  const key = `numen.recent.${vaultId}`
  const recent = ref<readonly string[]>([])
  const loaded = readRecent(storage, key).then((saved) => {
    recent.value = [...new Set([...recent.value, ...saved])].slice(0, RECENT_KEPT)
  })
  const fresh = ref('')
  let freshTimer: number | null = null

  const stopFresh = (): void => {
    if (freshTimer !== null) timer.stop(freshTimer)
    freshTimer = null
  }

  function remember(path: string): void {
    recent.value = [path, ...recent.value.filter((one) => one !== path)].slice(0, RECENT_KEPT)
    runInBackground(
      loaded.then(() => storage.setItem(key, JSON.stringify(recent.value))),
      reportFailure,
    )
  }

  function add(path: string): void {
    remember(path)
    fresh.value = path
    stopFresh()
    freshTimer = timer.start(() => {
      fresh.value = ''
      freshTimer = null
    }, FRESH_MS)
  }

  onScopeDispose(stopFresh)

  return { recent, fresh, remember, add }
}
