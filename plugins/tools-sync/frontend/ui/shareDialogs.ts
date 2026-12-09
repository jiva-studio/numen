import { defineComponent, h, onMounted } from 'vue'
import { createAcceptanceView, type AcceptanceViewOptions } from '../model/acceptance'
import { createInvitationView, type InvitationViewOptions } from '../model/invitation'
import AcceptInvitationDialog from './AcceptInvitationDialog.vue'
import ShareInvitationDialog from './ShareInvitationDialog.vue'

/** The dialog "Share...": its view is made when the dialog opens and stops asking the server once it closes. */
export function createShareDialog(options: InvitationViewOptions) {
  return defineComponent({
    name: 'ShareDialog',
    inheritAttrs: false,
    setup: () => {
      const view = createInvitationView(options)
      onMounted(() => {
        view.start().catch(view.fail)
      })
      return () => h(ShareInvitationDialog, { state: view })
    },
  })
}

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
