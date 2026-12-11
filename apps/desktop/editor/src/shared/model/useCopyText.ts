import { ref } from 'vue'
import { runInBackground, win } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type { MessageWriter } from './notices/messages'

const SHOWN_MS = 1500

/** Puts a text on the clipboard and says for a moment that it did. */
export function useCopyText(getText: () => string, writeMessage: MessageWriter) {
  const isCopied = ref(false)

  function copy(): void {
    const clipboard = win.navigator.clipboard as Clipboard | undefined
    if (!clipboard) return
    runInBackground(
      clipboard.writeText(getText()).then(() => {
        isCopied.value = true
        win.setTimeout(() => {
          isCopied.value = false
        }, SHOWN_MS)
      }),
      (error) => writeMessage(formatError(error), 'error'),
    )
  }

  return { isCopied, copy }
}
