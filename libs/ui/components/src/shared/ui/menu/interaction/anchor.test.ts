/**
 * Where a context menu opens for a pointer and for the keyboard.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { getContextMenuAnchor, useContextMenu } from './anchor'

const elements: HTMLElement[] = []

afterEach(() => elements.splice(0).forEach((each) => each.remove()))

const createElement = (): HTMLElement => {
  const element = document.createElement('div')
  element.getBoundingClientRect = () => ({ left: 10, bottom: 40 }) as DOMRect
  document.body.appendChild(element)
  elements.push(element)
  return element
}

/** Dispatches a context menu request on the element and gives what the handler made of it. */
const request = <T>(x: number, y: number, handle: (event: MouseEvent) => T): { result: T; event: MouseEvent } => {
  const element = createElement()
  const event = new MouseEvent('contextmenu', { clientX: x, clientY: y, cancelable: true })
  let result!: T
  element.addEventListener('contextmenu', (each) => {
    result = handle(each as MouseEvent)
  })
  element.dispatchEvent(event)
  return { result, event }
}

describe('the anchor of a context menu', () => {
  it('is the pointer where the pointer asked for it', () => {
    expect(request(120, 80, getContextMenuAnchor).result).toStrictEqual({ x: 120, y: 80 })
  })

  it('is under the element where the keyboard asked for it', () => {
    expect(request(0, 0, getContextMenuAnchor).result).toStrictEqual({ x: 10, y: 40 })
  })
})

describe('a context menu', () => {
  it('opens at the anchor and keeps the browser menu from showing', () => {
    const menu = useContextMenu()
    const { event } = request(0, 0, menu.open)
    expect(menu.anchor.value).toStrictEqual({ x: 10, y: 40 })
    expect(event.defaultPrevented).toBe(true)
  })

  it('has no anchor once it is closed', () => {
    const menu = useContextMenu()
    request(5, 6, menu.open)
    menu.close()
    expect(menu.anchor.value).toBeNull()
  })
})
