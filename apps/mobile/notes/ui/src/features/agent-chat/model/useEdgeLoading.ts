import { nextTick, watch, type Ref } from 'vue'

/** One end of a scrolled list that has more to load. Its key is what the next load starts from, and nothing when there is no more. */
export interface Edge {
  readonly getKey: () => string | undefined
  readonly load: () => void
}

/**
 * Loads more of a list when its scroller is within a quarter of its height of an end, after a scroll and after the
 * list changed. An edge asks once for a key, and again for the same key only after the scroller left that end.
 */
export function useEdgeLoading(
  scroller: Readonly<Ref<HTMLElement | null>>,
  edges: { readonly start?: Edge; readonly end?: Edge },
): { check: () => void } {
  const asked = new Map<Edge, string>()

  function checkEdge(edge: Edge, distance: number, margin: number): void {
    const key = edge.getKey()
    if (distance > margin) {
      asked.delete(edge)
      return
    }
    if (key === undefined || asked.get(edge) === key) return
    asked.set(edge, key)
    edge.load()
  }

  function check(): void {
    const element = scroller.value
    // A scroller that is not laid out has no ends to be near.
    if (!element?.clientHeight) return
    const margin = element.clientHeight / 4
    const { scrollTop, scrollHeight, clientHeight } = element
    if (edges.start) checkEdge(edges.start, scrollTop, margin)
    if (edges.end) checkEdge(edges.end, scrollHeight - scrollTop - clientHeight, margin)
  }

  watch(
    [scroller, () => edges.start?.getKey(), () => edges.end?.getKey()],
    async () => {
      // The position of the scroller is set once the list is drawn.
      await nextTick()
      check()
    },
    { flush: 'post', immediate: true },
  )

  return { check }
}
