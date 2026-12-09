import { defineComponent, h, onMounted } from 'vue'
import { createInvitationView, type InvitationViewOptions } from '../model/invitation'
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
