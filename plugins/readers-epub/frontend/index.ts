import { BookOpen } from '@lucide/vue'
import { definePlugin, type PluginContext } from '@numen/plugin-sdk'
import BookTab from './ui/BookTab.vue'
import { t } from './lib/t'

export { BookTab }

export default definePlugin({
  activate(plugin: PluginContext) {
    plugin.register.addReader({
      id: 'reader-epub',
      component: BookTab,
      get title() {
        return t('reader.title')
      },
      icon: BookOpen,
    })
  },
  deactivate() {
    // Cleanup if needed
  },
})
