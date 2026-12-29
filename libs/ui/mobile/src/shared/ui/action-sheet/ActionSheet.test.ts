import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { h, ref } from 'vue'
import ActionSheet from './ActionSheet.vue'
import type { SheetAction } from './ActionSheet.types'

const WIDTHS: readonly SheetAction[] = [
  { id: 'thin', text: 'Thin' },
  { id: 'thick', text: 'Thick' },
]

const mountSheet = (props: Record<string, unknown> = {}) =>
  mount(ActionSheet, {
    props: { open: true, title: 'Fence width', items: WIDTHS, cancelLabel: 'Cancel', ...props },
    attachTo: document.body,
  })

const getButton = (text: string): HTMLButtonElement | undefined =>
  [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
    (one) => one.textContent?.trim() === text,
  )

afterEach(() => {
  document.body.innerHTML = ''
})

describe('an action sheet', () => {
  it('passes an action on and closes', async () => {
    const sheet = mountSheet()
    await flushPromises()
    getButton('Thick')?.click()
    await flushPromises()
    expect(sheet.emitted('act')).toEqual([['thick']])
    expect(sheet.emitted('update:open')).toEqual([[false]])
  })

  it('keeps a confirming sheet open on a choice and closes it with done', async () => {
    const sheet = mountSheet({ current: 'thin', doneLabel: 'Done' })
    await flushPromises()
    getButton('Thick')?.click()
    await flushPromises()
    expect(sheet.emitted('act')).toEqual([['thick']])
    expect(sheet.emitted('update:open')).toBeUndefined()
    getButton('Done')?.click()
    await flushPromises()
    expect(sheet.emitted('done')).toHaveLength(1)
    expect(sheet.emitted('update:open')).toEqual([[false]])
  })

  it('closes with cancel and passes nothing on', async () => {
    const sheet = mountSheet({ doneLabel: 'Done' })
    await flushPromises()
    getButton('Cancel')?.click()
    await flushPromises()
    expect(sheet.emitted('cancel')).toHaveLength(1)
    expect(sheet.emitted('act')).toBeUndefined()
    expect(sheet.emitted('done')).toBeUndefined()
  })

  it('has a button after the current item alone, which closes the sheet and passes the item on', async () => {
    const sheet = mountSheet({ current: 'thin', isMenu: true, moreLabel: 'Actions for “Thin”' })
    await flushPromises()
    const more = document.body.querySelectorAll<HTMLButtonElement>(
      '[role="dialog"] button[aria-label="Actions for “Thin”"]',
    )
    expect(more).toHaveLength(1)

    more[0]?.click()
    await flushPromises()

    expect(sheet.emitted('more')).toEqual([['thin']])
    expect(sheet.emitted('act')).toBeUndefined()
    expect(sheet.emitted('update:open')).toEqual([[false]])
  })

  it('draws the foot-end slot after the foot actions and follows its state', async () => {
    const percent = ref(20)
    mount(ActionSheet, {
      props: {
        open: true,
        title: 'Barrels',
        items: WIDTHS,
        footActions: [{ id: 'new', text: 'New', icon: () => h('i') }],
      },
      slots: { 'foot-end': () => h('button', String(percent.value)) },
      attachTo: document.body,
    })
    await flushPromises()
    const getTexts = () =>
      [...document.body.querySelectorAll('.sheet-foot button')].map((one) => one.textContent.trim())
    expect(getTexts()).toEqual(['New', '20'])

    percent.value = 80
    await flushPromises()
    expect(getTexts()).toEqual(['New', '80'])
  })

  it('draws no confirming button without done words', async () => {
    mountSheet()
    await flushPromises()
    expect(getButton('Done')).toBeUndefined()
  })

  it('marks the current option', async () => {
    mountSheet({ current: 'thick' })
    await flushPromises()
    expect(getButton('Thick')?.getAttribute('aria-current')).toBe('true')
    expect(getButton('Thin')?.getAttribute('aria-current')).toBeNull()
  })
})
