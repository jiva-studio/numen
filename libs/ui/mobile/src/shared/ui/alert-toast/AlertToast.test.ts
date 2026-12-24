import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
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
    expect(showToast({ title: '' })?.childElementCount).toBe(0)
  })
})
