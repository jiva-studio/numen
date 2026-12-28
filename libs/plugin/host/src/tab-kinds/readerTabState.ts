/**
 * The state of a reader tab: the file it shows, the place in it, and what the reader hands its tab.
 */
import { reactive, shallowRef, watch } from 'vue'
import type { JsonValue, OpenBuffer, ReaderHandle, Selector, TextRange } from '@numen/plugin-sdk'
import { extractFilename } from './pane/pluginView'
import type { OpenTab } from './tabKinds'

const isSelector = (value: unknown): value is Selector =>
  // Stryker disable next-line ConditionalExpression: null saved value maps to null place in both branches
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** Makes the state of a tab at `targetPath`. The tab follows the renames of the file its reader attaches. */
export function createReaderState(
  pluginId: string,
  targetPath: string,
  saved: JsonValue | undefined,
) {
  const place = isSelector(saved) ? saved : null
  let reader: ReaderHandle | null = null
  const buffer = shallowRef<OpenBuffer | null>(null)
  const state = reactive({
    path: targetPath,
    file: targetPath,
    pluginId,
    title: extractFilename(targetPath),
    selector: place,
    ranges: null as readonly TextRange[] | null,
    place,
    savePlace: (next: Selector) => {
      state.place = next
    },
    reported: null as string | null,
    attachReader: (attached: ReaderHandle | null): void => {
      reader = attached
    },
    attachBuffer: (attached: OpenBuffer | null): void => {
      buffer.value = attached
    },
    close: (): Promise<boolean> => buffer.value?.close() ?? Promise.resolve(true),
    discard: (): void => buffer.value?.discard(),
    focusTab: (): void => reader?.focus(),
    measure: (): void => reader?.measure(),
    reportPlace: (next: string) => {
      state.reported = next
    },
  })

  watch(
    () => buffer.value?.state.value.path,
    (path) => {
      if (!path || path === state.path) return
      state.path = path
      state.file = path
      state.title = extractFilename(path)
    },
  )

  return state
}

export type ReaderState = ReturnType<typeof createReaderState>

export const getReaderOpenTab = (state: ReaderState): OpenTab =>
  state.reported ? { path: state.path, place: state.reported } : { path: state.path }
