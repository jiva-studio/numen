import { DOMWrapper, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import RestoreTypedDialog from './RestoreTypedDialog.vue'
import RestoreWordsDialog from './RestoreWordsDialog.vue'

const mounted: VueWrapper[] = []

const getBody = () => new DOMWrapper(document.body)

const reading = { proof: undefined, note: '', isProblem: false }

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})

describe('the restore dialogs', () => {
  it('ask only for the 12 recovery words', () => {
    mounted.push(
      mount(RestoreWordsDialog, {
        attachTo: document.body,
        props: { text: '', reading, problem: '', isBusy: false },
      }),
    )

    expect(getBody().text()).toContain('Enter your 12 recovery words.')
    expect(getBody().text()).not.toMatch(/server|Numen Account/)
  })

  it('say nothing about a server when the sheets are typed', () => {
    mounted.push(
      mount(RestoreTypedDialog, {
        attachTo: document.body,
        props: { sheets: ['', ''], reading, problem: '', isBusy: false },
      }),
    )

    expect(getBody().text()).toContain('Type the words of two sheets, one sheet in each field.')
    expect(getBody().text()).not.toMatch(/server|Numen Account/)
  })
})
