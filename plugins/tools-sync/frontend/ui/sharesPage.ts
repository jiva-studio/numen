import { defineComponent, h, onMounted } from 'vue'
import { createSharesView, type SharesViewOptions } from '../model/shares'
import SharesView from './SharesView.vue'

interface SharesPageOptions extends SharesViewOptions {
  readonly openIdentity?: (() => void) | undefined
}

export function createSharesPage(options: SharesPageOptions = {}) {
  const { openIdentity, ...viewOptions } = options
  return defineComponent({
    name: 'SharesPage',
    inheritAttrs: false,
    setup: () => {
      const view = createSharesView(viewOptions)
      onMounted(() => {
        view.load().catch(view.fail)
      })
      return () => h(SharesView, { view, openIdentity })
    },
  })
}
