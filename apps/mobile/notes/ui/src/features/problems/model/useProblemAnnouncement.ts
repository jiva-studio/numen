import { onScopeDispose, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { getAnnouncement, type AnnouncementState } from '../lib/announcement'
import type { Problem, ProblemSources } from '../lib/problems'

const STORAGE_KEY = 'numen.announced-problems'

function parseEvents(kept: string | null): readonly string[] {
  try {
    const events: unknown = JSON.parse(kept ?? '[]')
    return Array.isArray(events) ? events.filter((event) => typeof event === 'string') : []
  } catch {
    return []
  }
}

/**
 * Hands a serious problem to `onAnnounce` when it appears, the worst alone when several appear together. The storage
 * keeps what was announced, so a problem that lasts is not announced again at the next launch.
 */
export function useProblemAnnouncement(
  sources: Readonly<Ref<ProblemSources>>,
  storage: DevicePreferences,
  onAnnounce: (problem: Problem) => void,
): void {
  let isStopped = false
  let stop = (): void => undefined

  async function start(): Promise<void> {
    let state: AnnouncementState = {
      announced: parseEvents(await storage.getItem(STORAGE_KEY)),
      seen: [],
    }
    if (isStopped) return
    stop = watch(
      sources,
      (next) => {
        const { state: after, problem } = getAnnouncement(next, state)
        const kept = JSON.stringify(after.announced)
        const isKept = kept === JSON.stringify(state.announced)
        state = after
        if (!isKept)
          runInBackground(Promise.resolve(storage.setItem(STORAGE_KEY, kept)), reportFailure)
        if (problem) onAnnounce(problem)
      },
      { immediate: true },
    )
  }

  runInBackground(start(), reportFailure)
  onScopeDispose(() => {
    isStopped = true
    stop()
  })
}
