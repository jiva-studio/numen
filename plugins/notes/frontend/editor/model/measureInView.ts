/**
 * Measures the editor when more of it comes into view. On a page that slides in, CodeMirror measures at the first pixel,
 * finds nothing in view and keeps its estimated line heights, so a touch meets the wrong line.
 */
import { ViewPlugin } from '@codemirror/view'

const SHOWN_PARTS = [0.1, 0.5, 1]

export const measureInView = ViewPlugin.define((view) => {
  const onIntersect = (): void => {
    if (!view.inView) view.requestMeasure()
  }

  const observer =
    typeof IntersectionObserver === 'undefined'
      ? null
      : new IntersectionObserver(onIntersect, { threshold: SHOWN_PARTS })
  observer?.observe(view.scrollDOM)
  return { destroy: () => observer?.disconnect() }
})
