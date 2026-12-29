import { onBeforeUnmount, shallowRef, watch } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

const NOTICE_MS = 6000

/**
 * The one notice of the screen: the failure last shown, put away after six seconds or by `dismiss`. A dictation that
 * fails is shown by the reason `getDictationError` gives.
 */
export function useNotice(timer: Timer, getDictationError: () => string | null | undefined) {
  const failure = shallowRef<ActionFailure | null>(null)
  let handle: number | null = null

  const dismiss = (): void => {
    if (handle !== null) timer.stop(handle)
    handle = null
    failure.value = null
  }

  const show = (next: ActionFailure): void => {
    dismiss()
    failure.value = next
    handle = timer.start(dismiss, NOTICE_MS)
  }

  watch(getDictationError, (reason) =>
    createFailureReporter(show)(t('dictation.stopped'), reason ?? ''),
  )
  onBeforeUnmount(dismiss)

  return { failure, dismiss, show }
}
