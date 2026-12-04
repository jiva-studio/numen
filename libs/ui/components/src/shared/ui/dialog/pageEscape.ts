/**
 * Escape pressed while the focus is on the page itself, reported to the dialog that is not inert, the top one. A
 * focused button that turns disabled drops the focus to the body, outside the backdrop that listens for Escape.
 */
import { onBeforeUnmount, onMounted, type ShallowRef } from 'vue'
import { doc } from '@/shared/api/dom'
import { isComposingKey } from '@/shared/lib/dom/composition'
import { isInert } from './inertOutside'

export function usePageEscape(
  backdrop: Readonly<ShallowRef<HTMLElement | null>>,
  onEscape: () => void,
): void {
  const onKey = (event: KeyboardEvent): void => {
    if (isComposingKey(event)) return
    const isOnPage = event.target === doc.body || event.target === doc.documentElement
    if (event.key !== 'Escape' || !isOnPage || !backdrop.value || isInert(backdrop.value)) return
    onEscape()
  }

  onMounted(() => doc.addEventListener('keydown', onKey))
  onBeforeUnmount(() => doc.removeEventListener('keydown', onKey))
}
