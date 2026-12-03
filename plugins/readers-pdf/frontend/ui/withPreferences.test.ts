import { describe, expect, it } from 'vitest'
import { defineComponent, h, reactive } from 'vue'
import { mount } from '@vue/test-utils'
import type { PDFReaderPreferences } from '../model/preferences'
import { withPreferences } from './withPreferences'

const Probe = defineComponent({
  props: {
    path: { type: String, default: '' },
    preferences: { type: Object, default: undefined },
  },
  setup: (props) => () =>
    h('p', { 'data-path': props.path }, String(props.preferences?.defaultZoom)),
})

describe('withPreferences', () => {
  it('gives the component the settings next to what the host passes, and follows their change', async () => {
    const preferences = reactive<PDFReaderPreferences>({ defaultZoom: 'width' })

    const tab = mount(withPreferences(Probe, preferences), { props: { path: 'a.pdf' } })
    expect(tab.get('p').attributes('data-path')).toBe('a.pdf')
    expect(tab.get('p').text()).toBe('width')

    preferences.defaultZoom = 'page'
    await tab.vm.$nextTick()
    expect(tab.get('p').text()).toBe('page')
  })
})
