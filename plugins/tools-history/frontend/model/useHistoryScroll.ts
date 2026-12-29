/**
 * The scrolling of the History page of the phone: the position is kept in the tab state, and older changes load as the
 * end of the list comes near, also while the list does not fill the page.
 */
import { onMounted, watch, type Ref } from 'vue'
import type { HistoryTimeline } from './timeline'

export function useHistoryScroll(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getTimeline: () => HistoryTimeline,
) {
  const loadNearEnd = (): void => {
    const element = scroller.value
    if (!element) return
    const left = element.scrollHeight - element.scrollTop - element.clientHeight
    if (left <= element.clientHeight / 2) getTimeline().loadOlder()
  }

  onMounted(() => {
    if (scroller.value) scroller.value.scrollTop = getTimeline().place.scrollTop.value
    loadNearEnd()
  })
  watch(
    () => {
      const { days, status, place } = getTimeline()
      return [days.value, status.value, place.openRuns.value]
    },
    loadNearEnd,
    { flush: 'post' },
  )

  return {
    onScroll: (): void => {
      if (!scroller.value) return
      getTimeline().place.scrollTo(scroller.value.scrollTop)
      loadNearEnd()
    },
  }
}
