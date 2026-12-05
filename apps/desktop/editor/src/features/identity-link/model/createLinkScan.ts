import { ref } from 'vue'

/**
 * Whether the scan form reads the camera or shows the field to paste the link into. The field shows only when
 * the person asks for it. The scanner finds out by itself whether the machine has a camera and says so in its own
 * frame. A restart opens the camera again: the scanner stops after the first code it reads.
 */
export function createLinkScan() {
  const phase = ref<'camera' | 'paste'>('camera')
  const attempt = ref(0)

  function restart(): void {
    attempt.value += 1
  }

  function showPaste(): void {
    phase.value = 'paste'
  }

  return { phase, attempt, restart, showPaste }
}
