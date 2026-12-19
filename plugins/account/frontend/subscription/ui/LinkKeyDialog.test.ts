/** The dialog of the license key: the field, the button that links it and the problem with a refused key. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import LinkKeyDialog from './LinkKeyDialog.vue'

const mounted: VueWrapper[] = []

afterEach(() => {
  mounted.splice(0).forEach((one) => one.unmount())
})

const open = (props: { problem?: string; isLinking?: boolean; typed?: string } = {}) => {
  const wrapper = mount(LinkKeyDialog, {
    props: {
      problem: props.problem ?? '',
      isLinking: props.isLinking ?? false,
      modelValue: props.typed ?? '',
      'onUpdate:modelValue': (value: string) => wrapper.setProps({ modelValue: value }),
    },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

const getDialog = (): HTMLElement => {
  const found = document.body.querySelector<HTMLElement>('[role="dialog"]')
  if (found === null) throw new Error('no dialog')
  return found
}

const getField = (): HTMLInputElement => {
  const label = getDialog().querySelector('label')
  const field = document.getElementById(label?.htmlFor ?? '')
  if (!(field instanceof HTMLInputElement)) throw new Error('no field')
  return field
}

const getButton = (name: string): HTMLButtonElement => {
  const found = Array.from(getDialog().querySelectorAll('button')).find(
    (one) => (one.getAttribute('aria-label') ?? one.textContent.trim()) === name,
  )
  if (found === undefined) throw new Error(`no button ${name}`)
  return found
}

const type = async (text: string) => {
  const field = getField()
  field.value = text
  field.dispatchEvent(new Event('input'))
  await flushPromises()
}

const submit = async () => {
  getDialog().dispatchEvent(new Event('submit', { cancelable: true }))
  await flushPromises()
}

describe('LinkKeyDialog', () => {
  it('is named I have a key, with an empty field labelled License key that takes the focus', () => {
    open()

    expect(getDialog().querySelector('h2')?.textContent).toBe('I have a key')
    expect(getDialog().querySelector('label')?.textContent).toBe('License key')
    expect(getField().value).toBe('')
    expect(document.activeElement).toBe(getField())
  })

  it('cannot link an empty key', async () => {
    const wrapper = open()

    expect(getButton('Link key').disabled).toBe(true)
    await type('   ')
    expect(getButton('Link key').disabled).toBe(true)
    await submit()

    expect(wrapper.emitted('link')).toBeUndefined()
  })

  it('emits link when a typed key is submitted', async () => {
    const wrapper = open()

    await type('ABCDE-FGHIJ')
    expect(getButton('Link key').disabled).toBe(false)
    await submit()

    expect(wrapper.emitted('update:modelValue')).toStrictEqual([['ABCDE-FGHIJ']])
    expect(wrapper.emitted('link')).toHaveLength(1)
  })

  it('says Linking… and cannot link again while the key is being linked', () => {
    open({ typed: 'ABCDE', isLinking: true })

    expect(getButton('Linking…').disabled).toBe(true)
  })

  it('names the problem with the key under the field and marks the field', () => {
    open({ typed: 'ABCDE', problem: 'No subscription has this key.' })

    expect(getDialog().querySelector('[role="alert"]')?.textContent).toBe(
      'No subscription has this key.',
    )
    expect(getField().getAttribute('aria-invalid')).toBe('true')
  })

  it('opens the page about keys, the lost key page and cancels from the close button', async () => {
    const wrapper = open()

    getButton('About license keys').click()
    getButton('Lost your key?').click()
    getButton('Close').click()
    await flushPromises()

    expect(wrapper.emitted('open-page')).toStrictEqual([
      ['https://docs.numen.md/subscribe-sync/'],
      ['https://numen.md/sync/key'],
    ])
    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.emitted('link')).toBeUndefined()
  })
})
