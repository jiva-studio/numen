import { computed, onScopeDispose, shallowRef, type Ref } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { getDateLocale, getNow } from '@numen/ui'
import { isScreenShown, watchScreenHidden, watchScreenShown } from '@/shared/api/screen'
import { getChatDays } from '../lib/chatList'

/** The names of the loaded days change at local midnight and when the phone shows the app again. */
export function useChatDays(page: Ref<chathistory.ChatPage | null>, timer: Timer = browserTimer) {
  const now = shallowRef(getNow())
  let handle: number | undefined

  function stop(): void {
    if (handle !== undefined) timer.stop(handle)
    handle = undefined
  }

  function refresh(): void {
    stop()
    now.value = getNow()
    const midnight = new Date(now.value).setHours(24, 0, 0, 0)
    handle = timer.start(refresh, midnight - now.value)
  }

  const stopShown = watchScreenShown(refresh)
  const stopHidden = watchScreenHidden(stop)
  if (isScreenShown()) refresh()
  onScopeDispose(() => {
    stopShown()
    stopHidden()
    stop()
  })
  return computed(() => getChatDays(page.value?.chats ?? [], now.value, getDateLocale()))
}
