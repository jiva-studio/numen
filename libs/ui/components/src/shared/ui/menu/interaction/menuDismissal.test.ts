/**
 * The window events an open menu subscribes to, and releases.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, shallowRef, type ShallowRef } from 'vue'
import { useMenuDismissal, type MenuDismissalState } from './menuDismissal'

let mounted: { unmount: () => void } | null = null
const elements: HTMLElement[] = []

afterEach(() => {
  mounted?.unmount()
  mounted = null
  elements.splice(0).forEach((each) => each.remove())
})

const createElement = (): HTMLElement => {
  const element = document.createElement('div')
  document.body.appendChild(element)
  elements.push(element)
  return element
}

const press = (button = 0): PointerEvent =>
  new PointerEvent('pointerdown', { bubbles: true, composed: true, button })

const setup = (
  menuElement: HTMLElement | null = null,
  isIgnored?: (event: Event) => boolean,
  getFrom?: () => Element | null,
) => {
  const dismiss = vi.fn<() => void>()
  const menu: ShallowRef<HTMLElement | null> = shallowRef(menuElement)
  let dismissal: MenuDismissalState | null = null
  const host = defineComponent({
    setup() {
      dismissal = useMenuDismissal(menu, dismiss, isIgnored, getFrom)
      return () => null
    },
  })
  const wrapper = mount(host)
  mounted = wrapper
  return { dismiss, ground: dismissal as unknown as MenuDismissalState, wrapper }
}

describe('what dismisses the menu', () => {
  it('is a press anywhere, even where no menu is drawn yet', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    createElement().dispatchEvent(press())
    expect(dismiss).toHaveBeenCalledTimes(1)
  })

  it('is not a press on the element that opened the menu, which answers it itself', () => {
    const from = createElement()
    const { dismiss, ground } = setup(null, undefined, () => from)
    ground.listen()
    from.appendChild(document.createElement('span')).dispatchEvent(press())
    expect(dismiss).not.toHaveBeenCalled()
  })

  it('is a press the page itself would hold back', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    const element = createElement()
    element.addEventListener('pointerdown', (event) => event.stopPropagation())
    element.dispatchEvent(press())
    expect(dismiss).toHaveBeenCalledTimes(1)
  })

  it('is not a right-button press outside the menu', () => {
    const { dismiss, ground } = setup(createElement())
    ground.listen()
    createElement().dispatchEvent(press(2))
    expect(dismiss).not.toHaveBeenCalled()
  })

  it('is a scroll of the document after input', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    window.dispatchEvent(new Event('wheel'))
    document.dispatchEvent(new Event('scroll'))
    expect(dismiss).toHaveBeenCalledTimes(1)
  })

  it.each(['div', 'textarea'])('is not a scroll of an unrelated %s after input', (tag) => {
    const { dismiss, ground } = setup(createElement())
    ground.listen()
    const container = document.body.appendChild(document.createElement(tag))
    elements.push(container)
    window.dispatchEvent(new Event('wheel'))
    container.dispatchEvent(new Event('scroll'))
    expect(dismiss).not.toHaveBeenCalled()
  })

  it('is not a scroll before any input, as opening the menu causes one', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    document.dispatchEvent(new Event('scroll'))
    expect(dismiss).not.toHaveBeenCalled()
  })

  it('is not a scroll after input from an earlier opening', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    window.dispatchEvent(new Event('wheel'))
    ground.release()
    ground.listen()
    document.dispatchEvent(new Event('scroll'))
    expect(dismiss).not.toHaveBeenCalled()
  })

  it.each(['wheel', 'touchstart', 'keydown'])('is a scroll after %s', (name) => {
    const { dismiss, ground } = setup()
    ground.listen()
    window.dispatchEvent(new Event(name))
    document.dispatchEvent(new Event('scroll'))
    expect(dismiss).toHaveBeenCalledTimes(1)
  })

  it('is a change of the window size', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    window.dispatchEvent(new Event('resize'))
    expect(dismiss).toHaveBeenCalledTimes(1)
  })

  it('is Escape, which the page does not get to see', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    const event = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })
    window.dispatchEvent(event)
    expect(dismiss).toHaveBeenCalledTimes(1)
    expect(event.defaultPrevented).toBe(true)
  })

  it('is not any other key', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    const event = new KeyboardEvent('keydown', { key: 'a', cancelable: true })
    window.dispatchEvent(event)
    expect(dismiss).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
  })

  it('is not a press or a scroll inside the menu', () => {
    const menuElement = createElement()
    const inside = document.createElement('span')
    menuElement.appendChild(inside)
    const { dismiss, ground } = setup(menuElement)
    ground.listen()

    window.dispatchEvent(new Event('wheel'))
    inside.dispatchEvent(press())
    inside.dispatchEvent(new Event('scroll'))
    expect(dismiss).not.toHaveBeenCalled()
  })
})

describe('releasing the window', () => {
  const fire = (): void => {
    window.dispatchEvent(new Event('wheel'))
    createElement().dispatchEvent(press())
    document.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('resize'))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  }

  it('receives nothing once released, and registers passive capture listeners', () => {
    const addSpy = vi.spyOn(window, 'addEventListener')
    const removeSpy = vi.spyOn(window, 'removeEventListener')
    const { dismiss, ground } = setup(null, (event) => event.type === 'resize')
    ground.listen()

    expect(addSpy).toHaveBeenCalledWith('wheel', expect.any(Function), {
      capture: true,
      passive: true,
    })
    window.dispatchEvent(new Event('resize'))
    expect(dismiss).not.toHaveBeenCalled()

    ground.release()
    expect(removeSpy).toHaveBeenCalledWith('wheel', expect.any(Function), { capture: true })
    expect(removeSpy).toHaveBeenCalledWith('scroll', expect.any(Function), true)
    fire()
    expect(dismiss).not.toHaveBeenCalled()
    addSpy.mockRestore()
    removeSpy.mockRestore()
  })

  it('receives nothing once the menu is unmounted while still open', () => {
    const { dismiss, ground, wrapper } = setup()
    ground.listen()
    wrapper.unmount()
    mounted = null
    fire()
    expect(dismiss).not.toHaveBeenCalled()
  })
})

describe('listening twice in one opening', () => {
  it('keeps the input already seen', () => {
    const { dismiss, ground } = setup()
    ground.listen()
    window.dispatchEvent(new Event('wheel'))
    ground.listen()
    document.dispatchEvent(new Event('scroll'))
    expect(dismiss).toHaveBeenCalledTimes(1)
  })
})
