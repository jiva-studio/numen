import { defineComponent, h, type Component } from 'vue'
import type { NoteEditorEnvironment } from '../model/createNoteEditorEnvironment'

/** The component with the environment of the editors as a prop, over what the host passes to it. */
export function withEnvironment(
  component: Component,
  environment: NoteEditorEnvironment,
): Component {
  return defineComponent({
    name: 'WithEnvironment',
    inheritAttrs: false,
    setup:
      (_props, { attrs }) =>
      () =>
        h(component, { ...attrs, environment }),
  })
}
