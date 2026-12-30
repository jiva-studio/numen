import { nextTick, watch, type Ref } from 'vue'
import { measureRect, useWholeViewport } from '@numen/ui'
import type { ChatTarget } from '../lib/replyLinks'

/** How far in pixels a scroller at its end can be from it, because a scroll offset can be a fraction. */
const TOLERANCE = 2

interface MessageFocus {
  readonly getTarget: () => ChatTarget | undefined
  readonly getRow: (messageId: string) => HTMLElement | undefined
  readonly getTurns: () => readonly { readonly messageId?: string }[]
  readonly getHeaderHeight: () => number
  /** The reply that is arriving: a new value each time it grows. */
  readonly getLive?: () => unknown
}

function revealRow(scroller: HTMLElement, row: HTMLElement, header: number, foot: number): void {
  const bounds = measureRect(scroller)
  const message = measureRect(row)
  const height = Math.max(0, bounds.height - header - foot)
  const offset = Math.max(0, (height - message.height) / 2)
  scroller.scrollTop += message.top - bounds.top - header - offset
}

function useMessageFocus(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getSpace: () => number,
  getHeight: () => number,
  focus: MessageFocus,
): void {
  let last: ChatTarget | undefined
  const getRow = () => {
    const id = focus.getTarget()?.messageId
    return id ? focus.getRow(id) : undefined
  }
  watch(
    [scroller, focus.getTarget, getRow, focus.getTurns, getSpace, getHeight, focus.getHeaderHeight],
    ([element, target, row]) => {
      if (!element || !target || !row) {
        last = undefined
        return
      }
      if (target !== last) row.focus({ preventScroll: true })
      last = target
      revealRow(element, row, focus.getHeaderHeight(), getSpace())
    },
    { flush: 'post', immediate: true },
  )
}

function getVisibleRow(
  element: HTMLElement,
  focus: MessageFocus,
  ids: ReadonlySet<string | undefined>,
) {
  const top = measureRect(element).top + focus.getHeaderHeight()
  for (const turn of focus.getTurns()) {
    if (!turn.messageId || !ids.has(turn.messageId)) continue
    const row = focus.getRow(turn.messageId)
    if (row && measureRect(row).bottom > top) return row
  }
  return undefined
}

function preservePosition(scroller: Readonly<Ref<HTMLElement | null>>, focus: MessageFocus) {
  watch(focus.getTurns, async (next, before) => {
    const element = scroller.value
    if (!element || next[0]?.messageId === before[0]?.messageId) return
    const ids = new Set(next.map((turn) => turn.messageId))
    if (ids.has(focus.getTarget()?.messageId)) return
    const row = getVisibleRow(element, focus, ids)
    if (!row) return
    const offset = measureRect(row).top
    await nextTick()
    if (scroller.value === element && row.isConnected)
      element.scrollTop += measureRect(row).top - offset
  })
}

/**
 * Opens a scroller at its end, unless it opens at a message, and keeps one that is at its end there when the space under its content changes, when the arriving reply grows, and when the scroller gets lower,
 * as it does over the keyboard of a phone that makes the page smaller.
 */
export function useEndScroll(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getSpace: () => number,
  focus?: MessageFocus,
): void {
  const { viewport } = useWholeViewport(scroller)
  if (focus) {
    useMessageFocus(scroller, getSpace, () => viewport.value.height, focus)
    preservePosition(scroller, focus)
  }

  watch(
    scroller,
    (element) => {
      if (element && !focus?.getTarget()?.messageId) element.scrollTop = element.scrollHeight
    },
    { flush: 'post' },
  )

  watch(
    [getSpace, () => viewport.value.height, () => focus?.getLive?.()],
    async ([, height], [, previousHeight]) => {
      if (focus?.getTarget()?.messageId) return
      const element = scroller.value
      if (!element) return
      const lost = Math.max(0, previousHeight - height)
      const distance = element.scrollHeight - element.scrollTop - element.clientHeight - lost
      if (distance > TOLERANCE) return
      await nextTick()
      if (focus?.getTarget()?.messageId) return
      element.scrollTop = element.scrollHeight
    },
  )
}
