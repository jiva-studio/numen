import { onBeforeUnmount, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'

const NOTICE_MS = 6000

/** The one notice of the screen: the text last shown, put away after six seconds or when dismissed. */
export function useNotice(timer: Timer) {
  const text = ref('')
  let handle: number | null = null

  const dismiss = (): void => {
    if (handle !== null) timer.stop(handle)
    handle = null
    text.value = ''
  }

  onBeforeUnmount(dismiss)

  return {
    text,
    show: (next: string): void => {
      dismiss()
      text.value = next
      handle = timer.start(dismiss, NOTICE_MS)
    },
    dismiss,
  }
}
