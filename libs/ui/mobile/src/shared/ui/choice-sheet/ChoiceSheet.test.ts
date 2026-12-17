import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import ChoiceSheet from './ChoiceSheet.vue'
import { SECTIONS } from './fixtures/choices'

const mountSheet = (isOpen = true) =>
  mount(ChoiceSheet, {
    props: {
      open: isOpen,
      title: 'Vaults',
      sections: SECTIONS,
      actionLabel: 'New vault',
      currentLabel: 'Open now',
      awayLabel: 'Not on this phone',
    },
    attachTo: document.body,
  })

const getButtons = () => [
  ...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button'),
]

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a sheet of choices', () => {
  it('is a dialog named by its title while open', async () => {
    mountSheet()
    await flushPromises()
    const dialog = document.body.querySelector('[role="dialog"]')
    expect(dialog).not.toBeNull()
    expect(dialog?.textContent).toContain('Vaults')
  })

  it('draws nothing while closed', async () => {
    mountSheet(false)
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
  })

  it('marks the current choice', async () => {
    mountSheet()
    await flushPromises()
    const current = getButtons().filter((one) => one.getAttribute('aria-current') === 'true')
    expect(current.map((one) => one.textContent?.trim().slice(0, 7))).toEqual(['GGarden'])
  })

  it('hands on the id of a choice and closes', async () => {
    const sheet = mountSheet()
    await flushPromises()
    getButtons()
      .find((one) => one.textContent?.includes('Work'))
      ?.click()
    await flushPromises()
    expect(sheet.emitted('choose')).toEqual([['work']])
    expect(sheet.emitted('update:open')).toEqual([[false]])
  })

  it('acts on the action at its foot and closes', async () => {
    const sheet = mountSheet()
    await flushPromises()
    getButtons()
      .find((one) => one.textContent?.includes('New vault'))
      ?.click()
    await flushPromises()
    expect(sheet.emitted('act')).toHaveLength(1)
    expect(sheet.emitted('choose')).toBeUndefined()
  })

  it('says which choice is not on the device', async () => {
    mountSheet()
    await flushPromises()
    expect(document.body.querySelectorAll('[aria-label="Not on this phone"]')).toHaveLength(1)
  })
})
