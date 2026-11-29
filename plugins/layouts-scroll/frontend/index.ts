/**
 * Frontend entrypoint for the Scroll layout plugin: the tabs of a window as windows in columns on
 * one scrolling pane, drawn in the slot `layout`.
 */
import { definePlugin } from '@numen/plugin-sdk'
import ScrollLayout from './ui/ScrollLayout.vue'

export { ScrollLayout }

/** The id the manifest declares the view of the layout under. */
export const LAYOUT_VIEW = 'layout'

export default definePlugin({
  activate(plugin) {
    plugin.register.slotView({ id: LAYOUT_VIEW, component: ScrollLayout })
  },
})
