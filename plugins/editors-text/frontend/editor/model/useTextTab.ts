import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'
import type {
  BufferHost,
  Disposable,
  EditorSettings,
  PluginEvents,
  ReaderTabState,
} from '@numen/plugin-sdk'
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
 * of the vault names it, flushed when the window quits, saved before the tab closes. On unmount the
 * editor is destroyed and its text written; text that stays unwritten is kept for the flush of the window.
 */
export function useTextTab(
  state: Pick<ReaderTabState, 'path' | 'attachBuffer'>,
  deps: TextEditorDeps,
  host: Readonly<Ref<HTMLElement | null>>,
) {
  const { path } = state
  const file = useTextFile(path, deps.files)
  let textView: TextView | null = null
  const subscriptions: Disposable[] = []

  const showText = (text: string): TextDocument | null => {
    if (!host.value) return null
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
    state.attachBuffer?.(file.buffer)
    file.open(showText).catch(() => undefined)
  })

  const dispose = (): void => {
    for (const one of subscriptions) one.dispose()
  }

  onBeforeUnmount(() => {
    state.attachBuffer?.(null)
    const released = file.buffer.release()
    textView?.destroy()
    textView = null
    released.then((isWritten) => (isWritten ? dispose() : undefined), dispose)
  })

  return {
    isGone: file.isGone,
    failure: file.failure,
    hasUnsavedText: file.hasUnsavedText,
    keepMine: file.keepMine,
    takeFile: file.buffer.take,
  }
}
