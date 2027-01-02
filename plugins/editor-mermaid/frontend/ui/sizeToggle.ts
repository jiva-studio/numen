/**
 * A diagram fits the width of the note. A button switches a diagram too wide to stay readable
 * there to its full size, which scrolls, and back.
 */
import type { Disposable } from '@numen/plugin-sdk'
import { Button, createNamedIcon } from '@numen/ui'
import { h, render } from 'vue'
import { t } from '../lib/t'

// The smallest share of its natural width a diagram keeps its labels readable at.
const READABLE_SCALE = 0.8

export function createSizeToggle(element: HTMLElement, diagram: SVGSVGElement): Disposable | void {
  const natural = diagram.viewBox?.baseVal.width
  if (!natural) return
  const fullWidth = natural * READABLE_SCALE

  // The button has a row above the diagram and stays at the right edge while the diagram scrolls.
  const row = element.ownerDocument.createElement('div')
  row.style.cssText = 'display:flex;justify-content:flex-end'
  const host = element.ownerDocument.createElement('div')
  host.style.cssText = 'position:sticky;inset-inline-end:var(--editor-block-gutter, 0px)'
  host.hidden = true
  row.append(host)
  element.prepend(row)

  let isFullSize = false
  const draw = () => {
    const icon = createNamedIcon(isFullSize ? 'minimize-2' : 'maximize-2')
    const props = {
      variant: 'ghost',
      size: 'icon-small',
      style: 'color: var(--numen-hushed)',
      'aria-label': t('diagram.fullSize'),
      'aria-pressed': isFullSize,
      onClick: onToggle,
    } as const
    render(h(Button, props, { default: () => h(icon, { size: 16 }) }), host)
  }
  const onToggle = (event: Event) => {
    // A click on the diagram itself opens its source.
    event.stopPropagation()
    isFullSize = !isFullSize
    diagram.style.minWidth = isFullSize ? `${fullWidth}px` : ''
    draw()
  }

  const observer = new ResizeObserver(([entry]) => {
    if (entry && !isFullSize) host.hidden = entry.contentRect.width >= fullWidth
  })
  observer.observe(diagram)
  draw()
  return {
    dispose: () => {
      observer.disconnect()
      render(null, host)
    },
  }
}
