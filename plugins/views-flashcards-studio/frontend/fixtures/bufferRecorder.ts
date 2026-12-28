/**
 * A window that saves nothing: it records the files the tabs open and what each tab asks of the window, and
 * a test sets the state of a file.
 */
import { shallowRef, type ShallowRef } from 'vue'
import type { BufferEditor, BufferHost, BufferState } from '@numen/plugin-sdk'

type Request = 'recordEdit' | 'save' | 'flush' | 'keep' | 'take' | 'close' | 'discard'

/** One file a tab opened. */
export interface RecordedBuffer {
  readonly editor: BufferEditor
  readonly state: ShallowRef<BufferState>
  readonly requests: Request[]
  setState(state: Partial<BufferState>): void
  /** What the next closes answer. A close answers true until a test says otherwise. */
  setCloseAnswer(isClosed: boolean): void
}

export const createBufferRecorder = () => {
  const opened: RecordedBuffer[] = []

  const host: BufferHost = {
    open: (path, editor) => {
      const state = shallowRef<BufferState>({
        path,
        status: 'loading',
        error: null,
        hasUnsavedText: false,
      })
      const requests: Request[] = []
      let closeAnswer = true
      const record = (request: Request) => (): void => {
        requests.push(request)
      }
      opened.push({
        editor,
        state,
        requests,
        setState: (next) => {
          state.value = { ...state.value, ...next }
        },
        setCloseAnswer: (isClosed) => {
          closeAnswer = isClosed
        },
      })
      return {
        state,
        recordEdit: record('recordEdit'),
        save: record('save'),
        flush: async () => record('flush')(),
        keep: record('keep'),
        take: record('take'),
        close: async () => {
          record('close')()
          return closeAnswer
        },
        discard: record('discard'),
      }
    },
    track: () => {
      throw new Error('the tabs of the decks and the card models open their files one by one')
    },
    addFlushHandler: () => {
      throw new Error('the tabs of the decks and the card models leave the quit to the window')
    },
  }

  return {
    host,
    opened,
    /** The file opened last. */
    getLast: (): RecordedBuffer => {
      const last = opened.at(-1)
      if (!last) throw new Error('no tab opened a file')
      return last
    },
  }
}

/** Has the tab read its file and shows it the text, where the read answers one. */
export const loadFile = async ({ editor, state }: RecordedBuffer) => {
  const answer = await editor.read(state.value.path)
  if (answer.ok) editor.replaceText(answer.value.text)
  return answer
}

/** Has the tab write the text on screen over the version `at`. */
export const writeFile = ({ editor, state }: RecordedBuffer, at: string | null = null) =>
  editor.write(state.value.path, editor.getText(), at === null ? null : { text: '', at })
