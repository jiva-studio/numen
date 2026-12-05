/**
 * A primary-button press that lands outside an element, reported while the element is active. A
 * press on the element that opened it is left to that element, and a press of another button,
 * such as a right-click, is not reported.
 *
 * The window is listened to from mount to unmount; a press with no element
 * drawn yet is outside.
 */
import { onBeforeUnmount, onMounted } from 'vue'
import type { ShallowRef } from 'vue'

/**
 * Whether an event began inside the element. A press inside an open shadow root reaches the window
 * with the shadow host as its target, so the path of the event is read as well.
 */
export function isInside(element: Element | null, event: Event): boolean {
  if (!element) return false
  if (event.composedPath().includes(element)) return true
  const target = event.target
  return target instanceof Node && element.contains(target)
}

export function isPrimaryPress(event: Event): boolean {
  return !(event instanceof MouseEvent) || event.button === 0
}

export function useOutsidePress(
  element: Readonly<ShallowRef<HTMLElement | null>>,
  onOutside: () => void,
  isActive: () => boolean = () => true,
  getFrom?: () => Element | null | undefined,
): void {
  const onPress = (event: Event): void => {
    if (!isActive() || !isPrimaryPress(event) || isInside(element.value, event)) return
    if (isInside(getFrom?.() ?? null, event)) return
    onOutside()
  }

  onMounted(() => window.addEventListener('pointerdown', onPress, true))
  onBeforeUnmount(() => window.removeEventListener('pointerdown', onPress, true))
}
