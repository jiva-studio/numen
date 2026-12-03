import { defineComponent, h, type Component } from 'vue'
import type { Recordings } from '../types'

/** The component with the recordings of the plugin as a prop, over what the host passes to it. */
export function withRecordings(component: Component, recordings: Recordings): Component {
  return defineComponent({
    name: 'WithRecordings',
    inheritAttrs: false,
    setup:
      (_props, { attrs }) =>
      () =>
        h(component, { ...attrs, recordings }),
  })
}
