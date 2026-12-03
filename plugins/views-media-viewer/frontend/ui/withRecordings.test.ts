import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import type { Recordings } from '../types'
import { withRecordings } from './withRecordings'

const Probe = defineComponent({
  props: { path: { type: String, default: '' }, recordings: { type: Object, default: undefined } },
  setup: (props) => () => h('p', { 'data-path': props.path }, props.recordings ? 'has' : 'none'),
})

describe('withRecordings', () => {
  it('gives the component the recordings next to what the host passes', () => {
    const recordings = {} as Recordings

    const tab = mount(withRecordings(Probe, recordings), { props: { path: 'talks/a.mp3' } })

    expect(tab.get('p').attributes('data-path')).toBe('talks/a.mp3')
    expect(tab.get('p').text()).toBe('has')
  })
})
