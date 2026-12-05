import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginSearch from './PluginSearch.vue'

const mountSearch = (modelValue = '') => mount(PluginSearch, { props: { modelValue } })

describe('PluginSearch', () => {
  it('is a search field named Search plugins with the placeholder Search plugins…', () => {
    const field = mountSearch().get('input[type="search"]')

    expect(field.attributes('aria-label')).toBe('Search plugins')
    expect(field.attributes('placeholder')).toBe('Search plugins…')
  })

  it('gives the typed text as the model', async () => {
    const wrapper = mountSearch()

    await wrapper.get('input').setValue('tree')

    expect(wrapper.emitted('update:modelValue')).toStrictEqual([['tree']])
  })

  it('shows the model in the field', () => {
    expect((mountSearch('notes').get('input').element as HTMLInputElement).value).toBe('notes')
  })

  it('draws the clear button only while the field has text, and the button clears it', async () => {
    expect(mountSearch().find('button').exists()).toBe(false)
    const wrapper = mountSearch('notes')

    await wrapper.get('button[aria-label="Clear search"]').trigger('click')

    expect(wrapper.emitted('update:modelValue')).toStrictEqual([['']])
  })

  it('clears with Escape', async () => {
    const wrapper = mountSearch('notes')

    await wrapper.get('input').trigger('keydown.esc')

    expect(wrapper.emitted('update:modelValue')).toStrictEqual([['']])
  })
})
