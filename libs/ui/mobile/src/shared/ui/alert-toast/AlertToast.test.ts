import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import AlertToast from './AlertToast.vue'

let toast: ReturnType<typeof mountToast> | undefined

const mountToast = (props: { title: string; text?: string }) => mount(AlertToast, { props })

function showToast(props: { title: string; text?: string }): Element | null {
  toast = mountToast(props)
  return document.querySelector('[role="alert"]')
}

afterEach(() => {
  toast?.unmount()
})

describe('an alert toast', () => {
  it('is an alert with its title and its text', () => {
    const alert = showToast({ title: 'Seeds not sown', text: 'The bed is dry' })

    expect(alert?.textContent).toContain('Seeds not sown')
    expect(alert?.textContent).toContain('The bed is dry')
  })

  it('has nothing to press', () => {
    const alert = showToast({ title: 'Seeds not sown', text: 'The bed is dry' })

    expect(alert?.querySelector('button, a')).toBeNull()
  })

  it('keeps an empty alert for a screen reader while it has no title', () => {
    expect(showToast({ title: '' })?.textContent).toBe('')
  })
})

describe('a swipe of an alert toast', () => {
  const move = (type: string, dx: number, dy: number): void => {
    const title = document.querySelector('[role="alert"] p')
    title?.dispatchEvent(
      new MouseEvent(type, { bubbles: true, cancelable: true, clientX: 200 + dx, clientY: 80 + dy }),
    )
  }

  const swipe = async (dx: number, dy: number): Promise<void> => {
    showToast({ title: 'Seeds not sown', text: 'The bed is dry' })
    move('pointerdown', 0, 0)
    move('pointermove', dx / 2, dy / 2)
    move('pointerup', dx, dy)
    await nextTick()
  }

  it.each([
    ['up', 0, -40],
    ['to the left', -90, 5],
    ['to the right', 90, -5],
  ])('dismisses the toast on a swipe %s', async (_way, dx, dy) => {
    await swipe(dx, dy)

    expect(toast?.emitted('dismiss')).toHaveLength(1)
  })

  it.each([
    ['a tap', 0, 0],
    ['a short move up', 0, -20],
    ['a short move across', 60, 0],
    ['a move down', 0, 60],
  ])('keeps the toast after %s', async (_way, dx, dy) => {
    await swipe(dx, dy)

    expect(toast?.emitted('dismiss')).toBeUndefined()
  })

  it('keeps the toast when the browser takes the touch', async () => {
    showToast({ title: 'Seeds not sown' })
    move('pointerdown', 0, 0)
    move('pointermove', 0, -40)
    move('pointercancel', 0, -40)
    move('pointerup', 0, -40)
    await nextTick()

    expect(toast?.emitted('dismiss')).toBeUndefined()
  })

  it('dismisses the next toast too', async () => {
    await swipe(0, -40)
    await toast?.setProps({ title: '' })
    await toast?.setProps({ title: 'Beds not watered' })
    move('pointerdown', 0, 0)
    move('pointerup', 0, -40)
    await nextTick()

    expect(toast?.emitted('dismiss')).toHaveLength(2)
  })
})
