import { onScopeDispose, reactive, watch, type Ref } from 'vue'

/** Whether content lies above and below what a scrolled area shows. */
export interface ScrollEdges {
  readonly hasEarlier: boolean
  readonly hasLater: boolean
}

/**
 * Returns whether content lies above and below what a scrolled area shows, for the `scroll-fade-numen` utility. It
 * follows the size of the area and of its content; the caller calls `updateEdges` on a scroll.
 */
export function useScrollEdges(
  area: Readonly<Ref<HTMLElement | null>>,
  content?: Readonly<Ref<HTMLElement | null>>,
) {
  const edges = reactive({ hasEarlier: false, hasLater: false })
  let observer: ResizeObserver | undefined

  function updateEdges(): void {
    if (!area.value) return
    const { scrollTop, clientHeight, scrollHeight } = area.value
    edges.hasEarlier = scrollTop > 0
    edges.hasLater = scrollTop + clientHeight < scrollHeight - 1
  }

  watch(
    [area, () => content?.value],
    (elements) => {
      observer?.disconnect()
      updateEdges()
      if (typeof ResizeObserver === 'undefined') return
      observer = new ResizeObserver(updateEdges)
      for (const element of elements) if (element) observer.observe(element)
    },
    { flush: 'post', immediate: true },
  )
  onScopeDispose(() => observer?.disconnect())

  return { edges, updateEdges }
}
