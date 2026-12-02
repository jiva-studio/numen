import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'
import type { BufferHost, Disposable, EditorSettings, PluginEvents } from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import { createTextView, type TextView } from './createTextView'
import { useTextFile, type TextDocument } from './useTextFile'

/** What a text editor tab reads, writes and follows the vault through. */
export interface TextEditorDeps {
  readonly files: TextFiles
  readonly buffers: BufferHost | undefined
  readonly events: Pick<PluginEvents, 'onVaultChange'>
  readonly settings: Readonly<Ref<EditorSettings | undefined>>
}

/**
 * The text file of a tab shown in an editor over `host`: opened on mount, checked again when a change
 * of the vault names it, flushed when the window quits; the editor is destroyed on unmount.
 */
export function useTextTab(
  path: string,
  deps: TextEditorDeps,
  host: Readonly<Ref<HTMLElement | null>>,
) {
  const file = useTextFile(path, deps.files)
  let textView: TextView | null = null
  let isUnmounted = false
  const subscriptions: Disposable[] = []

  const showText = (text: string): TextDocument | null => {
    if (!host.value || isUnmounted) return null
    textView = createTextView(host.value, text, deps.settings.value, file.edit)
    return textView.document
  }

  watch(deps.settings, (settings) => {
    if (settings) textView?.applySettings(settings)
  })

  onMounted(() => {
    subscriptions.push(
      deps.events.onVaultChange((event) =>
        event.paths?.includes(path) ? file.checkDisk() : undefined,
      ),
    )
    if (deps.buffers) subscriptions.push(deps.buffers.track({ flush: file.flush }))
    file.open(showText).catch(() => undefined)
  })

  onBeforeUnmount(() => {
    isUnmounted = true
    for (const one of subscriptions) one.dispose()
    textView?.destroy()
    textView = null
  })

  return {
    conflict: file.conflict,
    failure: file.failure,
    keepMine: file.keepMine,
    takeFile: file.takeFile,
  }
}
