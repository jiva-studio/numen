import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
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

  it('stays open on the secondary action and confirms nothing', async () => {
    const sheet = mountSheet({ items: [], doneLabel: 'Done', secondaryLabel: 'Read more' })
    await flushPromises()
    getButton('Read more')?.click()
    await flushPromises()
    expect(sheet.emitted('secondary')).toHaveLength(1)
    expect(sheet.emitted('done')).toBeUndefined()
    expect(sheet.emitted('update:open')).toBeUndefined()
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
