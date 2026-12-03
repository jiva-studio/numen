import { defineComponent, h, type Component } from 'vue'
import type { PDFReaderPreferences } from '../model/preferences'

/** The component with the settings of the reader as a prop, over what the host passes to it. */
export function withPreferences(
  component: Component,
  preferences: PDFReaderPreferences,
): Component {
  return defineComponent({
    name: 'WithPreferences',
    inheritAttrs: false,
    setup:
      (_props, { attrs }) =>
      () =>
        h(component, { ...attrs, preferences }),
  })
}
