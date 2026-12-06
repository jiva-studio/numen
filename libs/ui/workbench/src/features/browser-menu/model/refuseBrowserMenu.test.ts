/**
 * A right-click in a window that is an application, not a website: the menu
 * of the webview, with its Reload, Back, Forward and Inspect Element, never
 * opens; the menus the application draws still do.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { refuseBrowserMenu } from './refuseBrowserMenu'

let stop: (() => void) | undefined

afterEach(() => {
  stop?.()
  stop = undefined
  document.body.innerHTML = ''
  document.getSelection()?.removeAllRanges()
})

const rightClick = (target: Element) => {
  const press = new MouseEvent('contextmenu', {
    bubbles: true,
    cancelable: true,
    clientX: 40,
    clientY: 40,
  })
  target.dispatchEvent(press)
  return press.defaultPrevented
}

const openWindow = (html: string) => {
  stop = refuseBrowserMenu()
  document.body.innerHTML = html
}

describe('a right-click in the window', () => {
  it('opens no browser menu on the page', () => {
    openWindow('<main><p>Entropy is the measure of disorder.</p></main>')

    expect(rightClick(document.querySelector('p')!)).toBe(true)
  })

  it('opens no browser menu in a text field', () => {
    openWindow('<input type="text" value="Reading list">')

    expect(rightClick(document.querySelector('input')!)).toBe(true)
  })

  it('opens no browser menu in a text area', () => {
    openWindow('<textarea>Reading list</textarea>')

    expect(rightClick(document.querySelector('textarea')!)).toBe(true)
  })

  it('opens no browser menu in editable text', () => {
    openWindow('<div contenteditable="true">Order of reading</div>')

    expect(rightClick(document.querySelector('div')!)).toBe(true)
  })

  it('opens no browser menu over selected text', () => {
    openWindow('<p>Entropy is the measure of disorder.</p>')
    const paragraph = document.querySelector('p')!
    document.getSelection()!.selectAllChildren(paragraph)

    expect(rightClick(paragraph)).toBe(true)
  })

  it('opens no browser menu where a view keeps the event to itself', () => {
    openWindow('<section><span>Order.md</span></section>')
    document
      .querySelector('section')!
      .addEventListener('contextmenu', (event) => event.stopPropagation())

    expect(rightClick(document.querySelector('span')!)).toBe(true)
  })

  it('still reaches the menu the application draws', () => {
    openWindow('<ul><li>Order.md</li></ul>')
    const openRowMenu = vi.fn()
    document.querySelector('li')!.addEventListener('contextmenu', openRowMenu)

    rightClick(document.querySelector('li')!)

    expect(openRowMenu).toHaveBeenCalledOnce()
  })

  it('opens the browser menu again once refusing stops', () => {
    openWindow('<p>Entropy</p>')
    stop!()
    stop = undefined

    expect(rightClick(document.querySelector('p')!)).toBe(false)
  })
})
