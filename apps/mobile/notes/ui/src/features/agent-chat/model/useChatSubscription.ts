import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { onMounted, onScopeDispose } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { useChatArchive } from './useChatArchive'

/** The first read supplies the revision used to subscribe to changes in this vault. */
export function useChatSubscription(
  history: chathistory.ChatHistoryApi,
  archive: ReturnType<typeof useChatArchive>,
  timer: Timer,
): void {
  const controller = new AbortController()
  const isStopped = () => controller.signal.aborted
  let retry: number | undefined

  async function connect(): Promise<void> {
    await archive.catalogue.load()
    if (isStopped()) return
    const revision = archive.catalogue.page.value?.revision ?? 0
    const stream = history.watchChanges(revision, controller.signal)
    for (;;) {
      const next = await stream.next()
      if (isStopped()) return
      if (next.done) {
        if (next.value) archive.catalogue.error.value = next.value
        break
      }
      if (next.value !== archive.catalogue.page.value?.revision) await archive.catalogue.load()
    }
    if (!isStopped()) retry = timer.start(start, 1000)
  }

  function start(): void {
    runInBackground(connect(), reportFailure)
  }

  onMounted(start)
  onScopeDispose(() => {
    controller.abort()
    if (retry !== undefined) timer.stop(retry)
  })
}
