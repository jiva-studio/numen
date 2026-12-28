/**
 * Frontend entrypoint for the PDF Reader plugin.
 */
import { FileText } from '@lucide/vue'
import { definePlugin, type PluginContext } from '@numen/plugin-sdk'
import DocumentTab from './ui/DocumentTab.vue'
import { createPDFReaderPreferences } from './model/preferences'
import { withPreferences } from './ui/withPreferences'
import { t } from './lib/t'

export { DocumentTab }
export * from './types'
export { documents } from './api/wire'
export { useDocumentReader } from './model/useDocumentReader'
export { useDocumentTab } from './model/useDocumentTab'
export { readPDFReaderPreferences, type PDFReaderPreferences } from './model/preferences'

export function activate(plugin: PluginContext): void {
  const preferences = createPDFReaderPreferences(plugin)
  plugin.register.addReader({
    id: 'reader-pdf',
    component: withPreferences(DocumentTab, preferences),
    get title() {
      return t('reader.title')
    },
    icon: FileText,
  })
}

export function deactivate(): void {
  // Cleanup if needed
}

export default definePlugin({
  activate,
  deactivate,
})
