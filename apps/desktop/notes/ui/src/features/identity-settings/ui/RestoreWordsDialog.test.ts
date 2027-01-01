import { DOMWrapper, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ProofReading } from '../model/readProof'
import RestoreTypedDialog from './RestoreTypedDialog.vue'
import RestoreWordsDialog from './RestoreWordsDialog.vue'

const mounted: VueWrapper[] = []

const getBody = () => new DOMWrapper(document.body)

const getSubmit = () => getBody().get('button[type="submit"]')

const EMPTY: ProofReading = { proof: undefined, note: '', isProblem: false }
const WHOLE: ProofReading = { proof: { words: ['legal'] }, note: 'Read', isProblem: false }

const mountWordsDialog = (reading: ProofReading, problem = '', isBusy = false) => {
  mounted.push(
    mount(RestoreWordsDialog, {
      attachTo: document.body,
      props: { text: '', reading, problem, isBusy },
    }),
  )
}

const mountTypedDialog = (reading: ProofReading, problem = '', isBusy = false) => {
  mounted.push(
    mount(RestoreTypedDialog, {
      attachTo: document.body,
      props: { sheets: ['', ''], reading, problem, isBusy },
    }),
  )
}

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})

describe('the restore dialogs', () => {
  it('ask only for the 12 recovery words, in one field', () => {
    mountWordsDialog(EMPTY)

    expect(getBody().get('h2').text()).toBe('Recovery words')
    expect(getBody().text()).toContain('Enter your 12 recovery words.')
    expect(getBody().text()).not.toMatch(/server|Numen Account/)
    expect(getBody().findAll('textarea')).toHaveLength(1)
    expect(getBody().findAll('input')).toHaveLength(0)
    expect(getSubmit().text()).toBe('Restore')
  })

  it('say nothing about a server when the sheets are typed, a sheet in each field', () => {
    mountTypedDialog(EMPTY)

    expect(getBody().get('h2').text()).toBe('Recovery kit: type')
    expect(getBody().text()).toContain('Type the words of two sheets, one sheet in each field.')
    expect(getBody().text()).not.toMatch(/server|Numen Account/)
    expect(getBody().findAll('textarea')).toHaveLength(2)
  })

  describe.each([
    ['words', mountWordsDialog],
    ['typed sheets', mountTypedDialog],
  ])('for the %s', (_name, mountProofDialog) => {
    it('wait for a whole proof and say what is read so far', () => {
      mountProofDialog({ proof: undefined, note: 'Read in part', isProblem: false })

      expect(getSubmit().attributes('disabled')).toBeDefined()
      expect(getBody().get('[role="status"]').text()).toBe('Read in part')
    })

    it('can restore once the proof is whole', () => {
      mountProofDialog(WHOLE)

      expect(getSubmit().attributes('disabled')).toBeUndefined()
    })

    it('say as an alert what is wrong with the entered text', () => {
      mountProofDialog({ proof: undefined, note: 'One word too many', isProblem: true })

      expect(getBody().get('[role="alert"]').text()).toBe('One word too many')
      expect(getSubmit().attributes('disabled')).toBeDefined()
    })

    it('say as an alert why the restore failed', () => {
      mountProofDialog(WHOLE, 'The words belong to another identity.')

      expect(getBody().get('[role="alert"]').text()).toBe('The words belong to another identity.')
      expect(getBody().find('[aria-invalid="true"]').exists()).toBe(false)
    })

    it('hold the fields and the button while the restore runs', () => {
      mountProofDialog(WHOLE, '', true)

      expect(getSubmit().text()).toBe('Restoring…')
      expect(getSubmit().attributes('disabled')).toBeDefined()
      for (const field of getBody().findAll('textarea')) {
        expect(field.attributes('disabled')).toBeDefined()
      }
    })
  })
})
