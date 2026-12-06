/** The shared modal: its roles, what closes it, and where the focus goes. */
import { DOMWrapper, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import Dialog from './Dialog.vue'
import { provideDialogHost } from './host'
import { isModalOpen } from './openModals'

const mounted = new Set<{ unmount: () => void }>()

const mountDialog = (props: Record<string, unknown> = {}) => {
  const wrapper = mount(Dialog, {
    attachTo: document.body,
    props: {
      label: 'Restore identity',
      closeLabel: 'Close',
      hint: 'Enter the words.',
      ...props,
    },
    slots: {
      default: '<input aria-label="Words" />',
      actions: '<button type="button">Cancel</button><button type="submit">Go</button>',
    },
  })
  const unmount = wrapper.unmount.bind(wrapper)
  wrapper.unmount = () => {
    mounted.delete(wrapper)
    unmount()
  }
  mounted.add(wrapper)
  return wrapper
}

const getBody = () => new DOMWrapper(document.body)

const pressAndRelease = async (target: Pick<DOMWrapper<Element>, 'trigger'>) => {
  for (const kind of ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'])
    await target.trigger(kind)
}

afterEach(() => {
  for (const wrapper of [...mounted]) wrapper.unmount()
  document.body.innerHTML = ''
})

const COMPOSING = [
  { mark: 'isComposing', init: { isComposing: true } },
  { mark: 'keyCode 229', init: { keyCode: 229 } },
]

describe('Dialog', () => {
  it('names the dialog by its title and draws the hint', () => {
    mountDialog()
    const box = getBody().get('[role="dialog"]')
    expect(box.attributes('aria-modal')).toBe('true')
    expect(document.getElementById(box.attributes('aria-labelledby')!)?.textContent).toBe(
      'Restore identity',
    )
    expect(getBody().text()).toContain('Enter the words.')
  })

  it('is a modal that is open while it is on the page, and one that is not once it is gone', () => {
    expect(isModalOpen()).toBe(false)
    const first = mountDialog()
    const second = mountDialog()
    expect(isModalOpen()).toBe(true)

    first.unmount()
    expect(isModalOpen()).toBe(true)
    second.unmount()

    expect(isModalOpen()).toBe(false)
  })

  it('focuses the first control when it opens', () => {
    mountDialog()
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Words')
  })

  it('emits cancel on Escape and on the backdrop, not on a press inside', async () => {
    const dialog = mountDialog()
    await getBody().get('[role="dialog"]').trigger('click')
    expect(dialog.emitted('cancel')).toBeUndefined()
    await getBody().get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    await pressAndRelease(getBody().get('[data-slot="dialog-backdrop"]'))
    expect(dialog.emitted('cancel')).toHaveLength(2)
  })

  it('emits cancel from the close button of the head', async () => {
    const dialog = mountDialog()
    await getBody().get('header button[aria-label="Close"]').trigger('click')
    expect(dialog.emitted('cancel')).toHaveLength(1)
    expect(dialog.emitted('submit')).toBeUndefined()
  })

  it('names the close button of the head with the given label', () => {
    mountDialog({ closeLabel: 'Закрыть' })
    expect(getBody().get('header button').attributes('aria-label')).toBe('Закрыть')
  })

  it('closes the dialog only when the press started on the backdrop', async () => {
    const dialog = mountDialog()
    const backdrop = getBody().get('[data-slot="dialog-backdrop"]')

    await getBody().get('input').trigger('pointerdown')
    await getBody().get('input').trigger('mousedown')
    await backdrop.trigger('pointerup')
    await backdrop.trigger('mouseup')
    await backdrop.trigger('click')

    expect(dialog.emitted('cancel')).toBeUndefined()
  })

  it.each(COMPOSING)(
    'keeps the dialog open when Escape cancels a composition ($mark)',
    async ({ init }) => {
      const dialog = mountDialog()
      await getBody()
        .get('input')
        .trigger('keydown', { key: 'Escape', ...init })
      expect(dialog.emitted('cancel')).toBeUndefined()
    },
  )

  it.each(COMPOSING)(
    'keeps the dialog open when Escape on the page cancels a composition ($mark)',
    ({ init }) => {
      const dialog = mountDialog()
      ;(document.activeElement as HTMLElement).blur()
      document.body.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, ...init }),
      )
      expect(dialog.emitted('cancel')).toBeUndefined()
    },
  )

  it('emits cancel on Escape when the focus has fallen to the page', () => {
    const dialog = mountDialog()
    ;(document.activeElement as HTMLElement).blur()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(dialog.emitted('cancel')).toHaveLength(1)
  })

  it('cancels only the top dialog on Escape from the page', () => {
    const under = mountDialog()
    const top = mountDialog({ label: 'Delete the vault' })
    ;(document.activeElement as HTMLElement).blur()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(top.emitted('cancel')).toHaveLength(1)
    expect(under.emitted('cancel')).toBeUndefined()
  })

  it('stops listening to the page when it closes', () => {
    const dialog = mountDialog()
    const emitted = dialog.emitted()
    dialog.unmount()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(emitted['cancel']).toBeUndefined()
  })

  it('emits submit from a form dialog', async () => {
    const dialog = mountDialog({ isForm: true })
    await getBody().get('form').trigger('submit')
    expect(dialog.emitted('submit')).toHaveLength(1)
  })

  it('returns the focus to the control that had it before', () => {
    const opener = document.createElement('button')
    document.body.append(opener)
    opener.focus()
    const dialog = mountDialog()
    dialog.unmount()
    expect(document.activeElement).toBe(opener)
  })
})

describe('Dialog accessibility', () => {
  it('describes the dialog by its hint', () => {
    mountDialog()
    const box = getBody().get('[role="dialog"]')
    expect(document.getElementById(box.attributes('aria-describedby')!)?.textContent).toBe(
      'Enter the words.',
    )
  })

  it('describes the dialog by the element given, not by the hint', () => {
    mountDialog({ describedBy: 'elsewhere' })
    expect(getBody().get('[role="dialog"]').attributes('aria-describedby')).toBe('elsewhere')
  })

  it('has no description when it has no hint', () => {
    mountDialog({ hint: '' })
    expect(getBody().get('[role="dialog"]').attributes('aria-describedby')).toBeUndefined()
  })

  it('makes the rest of the page inert while it is open and restores it after', () => {
    const page = document.createElement('main')
    const kept = document.createElement('aside')
    kept.inert = true
    document.body.append(page, kept)
    const dialog = mountDialog()
    expect(page.inert).toBe(true)
    expect(getBody().get('[data-slot="dialog-backdrop"]').attributes('inert')).toBeUndefined()
    dialog.unmount()
    expect(page.inert).toBe(false)
    expect(kept.inert).toBe(true)
  })

  it('focuses the panel when it has no control', () => {
    const dialog = mount(Dialog, {
      attachTo: document.body,
      props: { label: 'Done', closeLabel: 'Close' },
    })
    expect(document.activeElement).toBe(getBody().get('[role="dialog"]').element)
    dialog.unmount()
  })

  it('keeps Tab on the close button when the dialog has no control of its own', () => {
    mount(Dialog, { attachTo: document.body, props: { label: 'Done', closeLabel: 'Close' } })
    const close = getBody().get('button[aria-label="Close"]').element as HTMLElement
    close.focus()
    const event = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true })
    close.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(close)
  })

  it('skips a control that tabindex takes out of the order and wraps at a control that tabindex adds', () => {
    mount(Dialog, {
      attachTo: document.body,
      props: { label: 'Pick', closeLabel: 'Close' },
      slots: {
        default:
          '<button>First</button><div tabindex="0" data-testid="last">Last</div><button tabindex="-1">Skipped</button>',
      },
    })
    const last = getBody().get('[data-testid="last"]').element as HTMLElement
    last.focus()
    const event = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true })
    last.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Close')
  })

  it('wraps Shift+Tab from the close button to the last control', () => {
    mountDialog()
    const close = getBody().get('button[aria-label="Close"]').element as HTMLElement
    close.focus()
    const event = new KeyboardEvent('keydown', {
      key: 'Tab',
      shiftKey: true,
      bubbles: true,
      cancelable: true,
    })
    close.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(document.activeElement?.textContent).toBe('Go')
  })
})

describe('Dialog host', () => {
  const mountDialogInHost = () => {
    const host = document.createElement('main')
    document.body.append(host)
    const Root = defineComponent({
      setup() {
        provideDialogHost(ref(host))
        return () => h(Dialog, { label: 'Restore identity', closeLabel: 'Close' })
      },
    })
    mount(Root, { attachTo: document.body })
    return { host }
  }

  it('draws into the host element when one is provided', () => {
    const { host } = mountDialogInHost()
    expect(host.querySelector('[role="dialog"]')).not.toBeNull()
    expect(document.body.querySelector(':scope > [data-slot="dialog-backdrop"]')).toBeNull()
  })

  it('draws into the body when no host is provided', () => {
    mountDialog()
    expect(document.body.querySelector(':scope > [data-slot="dialog-backdrop"]')).not.toBeNull()
  })
})
