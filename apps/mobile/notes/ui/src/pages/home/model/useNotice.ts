import { onBeforeUnmount, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'

const NOTICE_MS = 6000

/** The one notice of the screen: the failure last shown, put away after six seconds or by `dismiss`. */
export function useNotice(timer: Timer) {
  const failure = shallowRef<ActionFailure | null>(null)
  let handle: number | null = null

  const dismiss = (): void => {
    if (handle !== null) timer.stop(handle)
    handle = null
    failure.value = null
  }

  onBeforeUnmount(dismiss)

  return {
    failure,
    dismiss,
    show: (next: ActionFailure): void => {
      dismiss()
      failure.value = next
      handle = timer.start(dismiss, NOTICE_MS)
    },
  }
}
