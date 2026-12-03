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
 * of the vault names it, flushed when the window quits. On unmount the editor is destroyed and its
 * text written; text that stays unwritten is kept for the flush of the window.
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
    // Stryker disable next-line LogicalOperator,ConditionalExpression: the element is gone once the tab is unmounted, which is the other half of the condition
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
    if (deps.buffers) subscriptions.push(deps.buffers.track(file.buffer))
    file.open(showText).catch(() => undefined)
  })

  const dispose = (): void => {
    for (const one of subscriptions) one.dispose()
  }

  onBeforeUnmount(() => {
    // Stryker disable next-line BooleanLiteral: the element is gone once the tab is unmounted, so `showText` stops at the first half of its condition
    isUnmounted = true
    const released = file.buffer.release()
    textView?.destroy()
    textView = null
    released.then((isWritten) => (isWritten ? dispose() : undefined), dispose)
  })

  return {
    conflict: file.conflict,
    failure: file.failure,
    keepMine: file.keepMine,
    takeFile: file.takeFile,
  }
}
