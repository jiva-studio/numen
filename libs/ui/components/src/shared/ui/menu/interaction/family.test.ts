/**
 * Which presses belong to another menu of the family.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { createMenuFamily } from './family'

const elements: HTMLElement[] = []

afterEach(() => elements.splice(0).forEach((each) => each.remove()))

const createElement = (): HTMLElement => {
  const element = document.createElement('div')
  document.body.appendChild(element)
  elements.push(element)
  return element
}

const pressOn = (target: Element): Event => {
  const event = new Event('pointerdown', { bubbles: true, composed: true })
  target.dispatchEvent(event)
  return event
}

describe('a press in a family of menus', () => {
  it('is in another menu when it landed in a menu that is not its own', () => {
    const family = createMenuFamily()
    const own = createElement()
    const other = createElement()
    family.replace(null, own)
    family.replace(null, other)
    expect(family.isInOther(own, pressOn(other))).toBe(true)
  })

  it('is not in another menu when it landed in its own', () => {
    const family = createMenuFamily()
    const own = createElement()
    const other = createElement()
    family.replace(null, own)
    family.replace(null, other)
    expect(family.isInOther(own, pressOn(own))).toBe(false)
  })

  it('is not in another menu when it landed outside every menu', () => {
    const family = createMenuFamily()
    const own = createElement()
    family.replace(null, own)
    expect(family.isInOther(own, pressOn(createElement()))).toBe(false)
  })

  it('is not in a menu that was dropped', () => {
    const family = createMenuFamily()
    const own = createElement()
    const other = createElement()
    family.replace(null, own)
    family.replace(null, other)
    family.replace(other, null)
    expect(family.isInOther(own, pressOn(other))).toBe(false)
  })
})
