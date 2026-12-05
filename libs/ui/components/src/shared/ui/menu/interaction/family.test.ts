/**
 * Which presses belong to another menu of the family.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick, shallowRef } from 'vue'
import { useMenuFamily } from './family'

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

/** A menu drawn in the element, with a menu under it drawn in the other element. */
const mountFamily = (parentElement: HTMLElement | null, childElement: HTMLElement | null) => {
  const parent = shallowRef<HTMLElement | null>(parentElement)
  const child = shallowRef<HTMLElement | null>(childElement)
  let parentFamily!: ReturnType<typeof useMenuFamily>
  let childFamily!: ReturnType<typeof useMenuFamily>
  const Child = defineComponent({
    setup() {
      childFamily = useMenuFamily(child)
      return () => null
    },
  })
  const Parent = defineComponent({
    setup() {
      parentFamily = useMenuFamily(parent)
      return () => h(Child)
    },
  })
  mount(Parent)
  return { parent, child, parentFamily, childFamily }
}

describe('a press in a family of menus', () => {
  it('is in another menu when it landed in the menu under or over its own', () => {
    const [parentElement, childElement] = [createElement(), createElement()]
    const family = mountFamily(parentElement, childElement)
    expect(family.parentFamily.isInOther(pressOn(childElement))).toBe(true)
    expect(family.childFamily.isInOther(pressOn(parentElement))).toBe(true)
  })

  it('is not in another menu when it landed in its own', () => {
    const [parentElement, childElement] = [createElement(), createElement()]
    const family = mountFamily(parentElement, childElement)
    expect(family.parentFamily.isInOther(pressOn(parentElement))).toBe(false)
  })

  it('is not in another menu when it landed outside every menu', () => {
    const family = mountFamily(createElement(), createElement())
    expect(family.parentFamily.isInOther(pressOn(createElement()))).toBe(false)
  })

  it('is not in a menu that was closed', async () => {
    const [parentElement, childElement] = [createElement(), createElement()]
    const family = mountFamily(parentElement, childElement)
    family.child.value = null
    await nextTick()
    expect(family.parentFamily.isInOther(pressOn(childElement))).toBe(false)
  })
})
