import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import SearchField from './SearchField.vue'

const LABELS = { label: 'Search', closeLabel: 'Close search', placeholder: 'Search the garden' }

const mountSearch = (open = false, modelValue = '') =>
  mount(SearchField, { props: { ...LABELS, open, modelValue }, attachTo: document.body })

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a closed search', () => {
  it('is a button named Search, and its field is out of reach', () => {
    const search = mountSearch()
    expect(search.get('button').attributes('aria-label')).toBe('Search')
    expect(search.get('button').attributes('aria-expanded')).toBe('false')
    expect(search.get('label').attributes('inert')).toBeDefined()
  })

  it('opens on a tap of the button and moves focus into its field', async () => {
    const search = mountSearch()
    await search.get('button').trigger('click')
    expect(search.emitted('update:open')).toEqual([[true]])
    await search.setProps({ open: true })
    await search.vm.$nextTick()
    expect(document.activeElement).toBe(search.get('input').element)
  })
})

describe('an open search', () => {
  it('turns its button into Close search', () => {
    expect(mountSearch(true).get('button').attributes('aria-label')).toBe('Close search')
  })

  it('takes what is typed', async () => {
    const search = mountSearch(true)
    await search.get('input').setValue('peas')
    expect(search.emitted('update:modelValue')).toEqual([['peas']])
  })

  it('closes and empties on its button', async () => {
    const search = mountSearch(true, 'peas')
    await search.get('button').trigger('click')
    expect(search.emitted('update:open')).toEqual([[false]])
    expect(search.emitted('update:modelValue')).toEqual([['']])
  })

  it('closes on Escape and gives focus to its button', async () => {
    const search = mountSearch(true, 'peas')
    await search.get('input').trigger('keydown', { key: 'Escape' })
    expect(search.emitted('update:open')).toEqual([[false]])
    expect(document.activeElement).toBe(search.get('button').element)
  })

  it('leaves the field open on any other key', async () => {
    const search = mountSearch(true, 'peas')
    await search.get('input').trigger('keydown', { key: 'a' })
    expect(search.emitted('update:open')).toBeUndefined()
  })
})
