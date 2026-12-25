import { onScopeDispose } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { watchScreenShown } from '@/shared/api/screen'
import type { ChatSettingsApi } from '../api/chatSettings'

/** Deletes the expired chats on each return to the app. Stops with the scope that called it. */
export function useRetentionRefresh(getApi: () => ChatSettingsApi | undefined): void {
  let isRunning = false

  async function refresh(api: ChatSettingsApi): Promise<void> {
    isRunning = true
    try {
      const refreshed = await api.retention.refreshRetention()
      if (!refreshed.ok) reportFailure(new Error(refreshed.error.message))
    } finally {
      isRunning = false
    }
  }

  function onShown(): void {
    const api = getApi()
    if (api && !isRunning) runInBackground(refresh(api), reportFailure)
  }

  onScopeDispose(watchScreenShown(onShown))
}
