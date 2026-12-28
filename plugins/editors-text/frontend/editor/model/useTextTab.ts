import { computed, onBeforeUnmount, onMounted, shallowRef, watch, type Ref } from 'vue'
import type {
  BufferHost,
  EditorSettings,
  FileFailure,
  OpenBuffer,
  ReaderTabState,
} from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import { createTextFileEditor } from './createTextFileEditor'
import { createTextScreen } from './createTextScreen'

/** What a text editor tab reads and writes its file through. A window with no `buffers` opens no text. */
export interface TextEditorDeps {
  readonly files: TextFiles
  readonly buffers: Pick<BufferHost, 'open'> | undefined
  readonly settings: Readonly<Ref<EditorSettings | undefined>>
}

const NO_BUFFERS: FileFailure = 'unreachable'

/**
 * The text file of a tab shown in an editor over `host`. The window reads and saves the file; the editor is
 * drawn once the file is read. Text that stays unwritten after an unmount is kept for the quit of the window.
 */
export function useTextTab(
  state: Pick<ReaderTabState, 'path' | 'attachBuffer'>,
  deps: TextEditorDeps,
  host: Readonly<Ref<HTMLElement | null>>,
) {
  const buffer = shallowRef<OpenBuffer | null>(null)
  const screen = createTextScreen({
    host,
    settings: deps.settings,
    onEdit: () => buffer.value?.recordEdit(),
  })

  watch(deps.settings, (settings) => {
    if (settings) screen.applySettings(settings)
  })

  // The window puts no text on screen for an empty file.
  watch(
    () => buffer.value?.state.value.status,
    (status) => {
      if (status === 'clean') screen.draw()
    },
  )

  onMounted(() => {
    if (!deps.buffers) return
    buffer.value = deps.buffers.open(state.path, createTextFileEditor(deps.files, screen))
    state.attachBuffer?.(buffer.value)
  })

  onBeforeUnmount(() => {
    state.attachBuffer?.(null)
    screen.remove()
    buffer.value?.close().catch(() => undefined)
  })

  return {
    isGone: computed(() => buffer.value?.state.value.status === 'gone'),
    error: computed(() => (deps.buffers ? buffer.value?.state.value.error : NO_BUFFERS) ?? null),
    hasUnsavedText: computed(() => buffer.value?.state.value.hasUnsavedText ?? false),
    keepMine: () => buffer.value?.keep(),
    takeFile: () => buffer.value?.take(),
  }
}
