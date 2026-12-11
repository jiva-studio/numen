import { defineComponent, h } from 'vue'
import { createAcceptanceView, type AcceptanceViewOptions } from '../model/acceptance'
import AcceptInvitationDialog from './AcceptInvitationDialog.vue'

/** The dialog "Accept a shared folder": its view stops asking the server once the dialog closes. */
export function createAcceptDialog(options: AcceptanceViewOptions) {
  return defineComponent({
    name: 'AcceptDialog',
    inheritAttrs: false,
    setup: () => {
      const view = createAcceptanceView(options)
      return () => h(AcceptInvitationDialog, { view })
    },
  })
}
