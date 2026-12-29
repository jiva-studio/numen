/**
 * Keeps the person's place in a scrolled list whose rows change above it: the first row in view stays
 * where it is. A row is an element with `data-anchor`, and a list at its top stays at its top.
 */
import { watch, type Ref } from 'vue'
import { measureRect } from '@numen/ui'

interface Anchor {
  readonly key: string
  readonly top: number
}

const listRows = (element: HTMLElement) => [
  ...element.querySelectorAll<HTMLElement>('[data-anchor]'),
]

function findAnchor(element: HTMLElement): Anchor | undefined {
  if (element.scrollTop === 0) return undefined
  const edge = measureRect(element).top
  const row = listRows(element).find((one) => measureRect(one).bottom > edge)
  const key = row?.dataset['anchor']
  return row && key ? { key, top: measureRect(row).top } : undefined
}

export function useKeptPlace(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getRows: () => readonly unknown[],
): void {
  let anchor: Anchor | undefined

  watch(
    getRows,
    () => {
      anchor = scroller.value ? findAnchor(scroller.value) : undefined
    },
    { flush: 'pre' },
  )
  watch(
    getRows,
    () => {
      const element = scroller.value
      if (!element || !anchor) return
      const { key, top } = anchor
      const row = listRows(element).find((one) => one.dataset['anchor'] === key)
      if (row) element.scrollTop += measureRect(row).top - top
    },
    { flush: 'post' },
  )
}
