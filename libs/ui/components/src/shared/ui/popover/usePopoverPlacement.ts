/**
 * Places a panel in the browser top layer under the right edge of its anchor, where no scroll bar or
 * stacking context of the page can paint over it, and places it again when the window is resized.
 */
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { Ref, ShallowRef } from 'vue'
import { measureRect, measureWindow, win } from '@/shared/api/dom'

export function usePopoverPlacement(
  isOpen: Readonly<Ref<boolean>>,
  anchor: Readonly<ShallowRef<HTMLElement | null>>,
  panel: Readonly<ShallowRef<HTMLElement | null>>,
) {
  const style = ref<Record<string, string>>({})

  watch(isOpen, (open) => {
    win.removeEventListener('resize', place)
    if (!open) return
    win.addEventListener('resize', place)
    place()
    nextTick(show).catch(() => undefined)
  })

  onBeforeUnmount(() => win.removeEventListener('resize', place))

  function place(): void {
    const rect = measureRect(anchor.value)
    if (!rect) return
    style.value = {
      top: `calc(${rect.bottom}px + var(--popover-offset))`,
      right: `${measureWindow().width - rect.right}px`,
    }
  }

  function show(): void {
    if (typeof panel.value?.showPopover === 'function') panel.value.showPopover()
  }

  return { style }
}
