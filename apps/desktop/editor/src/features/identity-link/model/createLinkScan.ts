import { ref } from 'vue'
import { runInBackground } from '@numen/ui'

/**
 * Whether the scan form checks the camera, reads it, says that the machine has none, or shows the field to paste
 * the link into. The field shows only when the person asks for it. The check waits as long as the system takes,
 * since the system may ask the person to allow the camera first. A restart opens the camera again: the scanner
 * stops after the first code it reads.
 */
export function createLinkScan(findCamera: () => Promise<boolean>) {
  const phase = ref<'checking' | 'camera' | 'missing' | 'paste'>('checking')
  const attempt = ref(0)
  let isDisposed = false

  async function detect(): Promise<void> {
    const isFound = await findCamera().catch(() => false)
    if (isDisposed || phase.value !== 'checking') return
    phase.value = isFound ? 'camera' : 'missing'
  }

  function open(): void {
    runInBackground(detect(), () => undefined)
  }

  function restart(): void {
    attempt.value += 1
  }

  function showPaste(): void {
    phase.value = 'paste'
  }

  function dispose(): void {
    isDisposed = true
  }

  return { phase, attempt, open, dispose, restart, showPaste }
}
