/**
 * A window that records the file a tab opens and what the tab asks of it, and answers the state a test
 * sets. It reads nothing, saves nothing and decides nothing.
 */
import { shallowRef } from 'vue'
import type { BufferEditor, BufferHost, BufferState, OpenBuffer } from '@numen/plugin-sdk'

export const createRecordedBuffers = () => {
  const calls: string[] = []
  const state = shallowRef<BufferState>({
    path: '',
    status: 'loading',
    error: null,
    hasUnsavedText: false,
  })
  let editor: BufferEditor | null = null

  const record = (call: string) => () => {
    calls.push(call)
  }
  const buffer: OpenBuffer = {
    state,
    recordEdit: record('recordEdit'),
    save: record('save'),
    flush: async () => record('flush')(),
    keep: record('keep'),
    take: record('take'),
    close: async () => {
      calls.push('close')
      return true
    },
    discard: record('discard'),
  }
  const open: BufferHost['open'] = (path, opened) => {
    calls.push(`open ${path}`)
    editor = opened
    state.value = { ...state.value, path }
    return buffer
  }

  return {
    open,
    /** What the tab asked of the window, in order. */
    calls,
    /** The open file the window gave the tab. */
    buffer,
    setState: (next: Partial<BufferState>): void => {
      state.value = { ...state.value, ...next }
    },
    /** The editor the tab opened its file with. */
    getEditor: (): BufferEditor => {
      if (!editor) throw new Error('the tab opened no file')
      return editor
    },
  }
}
