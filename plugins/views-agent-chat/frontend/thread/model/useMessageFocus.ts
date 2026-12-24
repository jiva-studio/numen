import { computed, nextTick, shallowRef, watch, type Ref } from 'vue'
import { measureRect, useWholeViewport } from '@numen/ui'
import type { MessageFocus, Turn } from '../../types'

interface FocusOptions {
  readonly area: Readonly<Ref<HTMLElement | null>>
  readonly getFocus: () => MessageFocus | undefined
  readonly getTurns: () => readonly Turn[]
  readonly getRow: (messageId: string) => HTMLElement | undefined
}

function reveal(area: HTMLElement, row: HTMLElement): void {
  const bounds = measureRect(area)
  const message = measureRect(row)
  const offset = Math.max(0, (bounds.height - message.height) / 2)
  area.scrollTop += message.top - bounds.top - offset
}

/** A thread follows the selected message until the reader returns to the foot. */
export function useMessageFocus({ area, getFocus, getTurns, getRow }: FocusOptions) {
  const { viewport } = useWholeViewport(area)
  const released = shallowRef<MessageFocus>()
  const active = computed(() => {
    const focus = getFocus()
    return focus === released.value ? undefined : focus
  })
  const row = computed(() => active.value && getRow(active.value.messageId))
  let previous: MessageFocus | undefined
  let isPaging = false

  watch(getTurns, async (next, before) => {
    const element = area.value
    if (!element || active.value) return
    const target = getVisibleRow(element, before, next, getRow)
    if (!target) return
    const offset = measureRect(target).top
    isPaging = true
    await nextTick()
    isPaging = false
    if (area.value === element && target.isConnected && !active.value)
      element.scrollTop += measureRect(target).top - offset
  })

  watch(
    [area, active, row, getTurns, () => viewport.value.height],
    ([element, focus, target]) => {
      if (!element || !focus || !target) {
        previous = undefined
        return
      }
      if (focus !== previous) target.focus({ preventScroll: true })
      previous = focus
      reveal(element, target)
    },
    { immediate: true, flush: 'post' },
  )

  return {
    isFollowing: computed(() => active.value !== undefined),
    isPaging: () => isPaging,
    release: () => {
      released.value = getFocus()
    },
  }
}

function getVisibleRow(
  element: HTMLElement,
  before: readonly Turn[],
  next: readonly Turn[],
  getRow: FocusOptions['getRow'],
) {
  if (next[0]?.id === before[0]?.id) return
  const ids = new Set(next.map((turn) => turn.id))
  const top = measureRect(element).top
  for (const turn of before) {
    if (!ids.has(turn.id)) continue
    const target = getRow(turn.id)
    if (target && measureRect(target).bottom > top) return target
  }
  return undefined
}
