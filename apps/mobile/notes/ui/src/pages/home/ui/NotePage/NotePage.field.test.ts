/**
 * The field of the note page while its text changes from elsewhere, and while the keyboard composes a word.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createVaultFile } from '@/entities/file'
import NotePage from './NotePage.vue'

const FILE = createVaultFile('Shopping list.md', true, false)

function mountField(prose: string) {
  const page = mount(NotePage, {
    attachTo: document.body,
    props: { file: FILE, vaultName: 'Home', files: [FILE], isEditing: true, prose },
  })
  return { page, field: page.get('textarea').element }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the field of a note', () => {
  it('leaves the caret at its place in the text when lines are added above and below it', async () => {
    const { page, field } = mountField('milk\nbread\ntea\n')
    field.focus()
    field.setSelectionRange(8, 8)

    await page.setProps({ prose: 'list\nmilk\nbread\ntea\nsalt\n' })

    expect(field.value).toBe('list\nmilk\nbread\ntea\nsalt\n')
    expect(field.value.slice(0, field.selectionStart)).toBe('list\nmilk\nbre')
    expect(field.selectionEnd).toBe(field.selectionStart)
  })

  it('leaves the selected text selected when lines change above and below it', async () => {
    const { page, field } = mountField('milk\nbread\ntea\n')
    field.focus()
    field.setSelectionRange(5, 10)

    await page.setProps({ prose: 'oat milk\nbread\ntea, salt\n' })

    expect(field.value).toBe('oat milk\nbread\ntea, salt\n')
    expect(field.value.slice(field.selectionStart, field.selectionEnd)).toBe('bread')
  })

  it('keeps the position of the caret when a line is added below it', async () => {
    const { page, field } = mountField('milk, eggs\nbread\n')
    field.focus()
    field.setSelectionRange(10, 10)

    await page.setProps({ prose: 'milk, eggs\noat milk\nbread\n' })

    expect(field.value).toBe('milk, eggs\noat milk\nbread\n')
    expect(field.selectionStart).toBe(10)
  })

  it('leaves the caret at the end of the text when the core ends it with a line break', async () => {
    const { page, field } = mountField('milk, eggs')
    field.focus()
    field.setSelectionRange(10, 10)

    await page.setProps({ prose: 'milk, eggs\n' })

    expect(field.value).toBe('milk, eggs\n')
    expect(field.selectionStart).toBe(10)
  })

  it('emits the text of a word during its composition', () => {
    const { page, field } = mountField('milk')
    field.dispatchEvent(new CompositionEvent('compositionstart'))
    field.value = 'milk, eg'
    field.dispatchEvent(new InputEvent('input', { isComposing: true }))

    expect(page.emitted('update:prose')).toEqual([['milk, eg']])
  })

  it('shows a change from elsewhere during the composition of a word', async () => {
    const { page, field } = mountField('milk\nbread\n')
    field.dispatchEvent(new CompositionEvent('compositionstart'))

    await page.setProps({ prose: 'milk\nbread\ntea\n' })

    expect(field.value).toBe('milk\nbread\ntea\n')
  })

  it('shows a change from elsewhere after the word that is being composed', async () => {
    const { page, field } = mountField('milk\nbread\n')
    await page.setProps({ 'onUpdate:prose': (prose: string) => page.setProps({ prose }) })
    const compose = async (text: string) => {
      field.value = text
      field.dispatchEvent(new InputEvent('input', { isComposing: true }))
      await flushPromises()
    }
    field.dispatchEvent(new CompositionEvent('compositionstart'))
    await compose('milk, eg\nbread\n')

    await page.setProps({ prose: 'milk, eg\nbread\ntea\n' })
    expect(field.value).toBe('milk, eg\nbread\n')

    await compose('milk, eggs\nbread\n')
    expect(page.props('prose')).toBe('milk, eggs\nbread\ntea\n')
    expect(field.value).toBe('milk, eggs\nbread\n')

    field.dispatchEvent(new CompositionEvent('compositionend'))
    await flushPromises()
    expect(field.value).toBe('milk, eggs\nbread\ntea\n')
  })
})
