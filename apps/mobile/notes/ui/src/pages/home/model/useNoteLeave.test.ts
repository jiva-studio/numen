/** When the edits of the open note are written, and when its page may be left, over a note whose write the test answers. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { NoteEditor } from '@/features/note-editor'
import { useNoteLeave } from './useNoteLeave'

function createEditor(text: string) {
  const answers: ((isWritten: boolean) => void)[] = []
  const written: string[] = []
  const prose = ref(text)
  const editor: NoteEditor = {
    prose,
    isReading: ref(false),
    setProse: (next) => {
      prose.value = next
    },
    open: () => undefined,
    refresh: () => undefined,
    save: () => undefined,
    stop: () => undefined,
    saveEdits: () => {
      written.push(prose.value)
      return new Promise((resolve) => answers.push(resolve))
    },
  }
  async function answerWrite(isWritten = true): Promise<void> {
    answers.shift()?.(isWritten)
    await flushPromises()
  }
  return { editor, written, answerWrite }
}

function mountLeave(getEditor: () => NoteEditor | null) {
  const onGoBack = vi.fn()
  let leave!: ReturnType<typeof useNoteLeave>
  const wrapper = mount(
    defineComponent({
      setup() {
        leave = useNoteLeave({ getEditor, onGoBack })
        return () => h('div')
      },
    }),
  )
  return { ...leave, onGoBack, wrapper }
}

function hideApp(): void {
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
  document.dispatchEvent(new Event('visibilitychange'))
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('useNoteLeave', () => {
  it('goes back once the edits are written', async () => {
    const { editor, written, answerWrite } = createEditor('milk, eggs')
    const { leaving, onGoBack } = mountLeave(() => editor)

    leaving.goBack()
    await flushPromises()
    expect(written).toEqual(['milk, eggs'])
    expect(onGoBack).not.toHaveBeenCalled()

    await answerWrite()
    expect(onGoBack).toHaveBeenCalledOnce()
  })

  it('goes back at once when no note is open', async () => {
    const { leaving, saveEdits, onGoBack } = mountLeave(() => null)

    leaving.goBack()
    await flushPromises()

    expect(onGoBack).toHaveBeenCalledOnce()
    expect(await saveEdits()).toBe(true)
  })

  it('stays while the edits cannot be written, and goes back once they can', async () => {
    const { editor, answerWrite } = createEditor('---')
    const { leaving, onGoBack } = mountLeave(() => editor)
    leaving.goBack()
    await answerWrite(false)
    expect(onGoBack).not.toHaveBeenCalled()

    editor.setProse('milk, eggs')
    leaving.goBack()
    await answerWrite()

    expect(onGoBack).toHaveBeenCalledOnce()
  })

  it('writes what is typed during the write before it goes back', async () => {
    const { editor, written, answerWrite } = createEditor('milk')
    const { leaving, onGoBack } = mountLeave(() => editor)
    leaving.goBack()
    editor.setProse('milk, eggs')
    await answerWrite()
    expect(written).toEqual(['milk', 'milk, eggs'])
    expect(onGoBack).not.toHaveBeenCalled()

    await answerWrite()
    expect(onGoBack).toHaveBeenCalledOnce()
  })

  it('leaves only for the last of several requests', async () => {
    const { editor, answerWrite } = createEditor('milk')
    const { leaving, onGoBack } = mountLeave(() => editor)
    leaving.goBack()
    leaving.goBack()
    const last = leaving.save()

    for (let request = 0; request < 3; request++) await answerWrite()

    expect(await last).toBe(true)
    expect(onGoBack).not.toHaveBeenCalled()
  })

  it('writes the edits when the phone hides the app, and stays on the note', async () => {
    const { editor, written, answerWrite } = createEditor('milk, eggs')
    const { onGoBack } = mountLeave(() => editor)

    hideApp()
    await answerWrite()

    expect(written).toEqual(['milk, eggs'])
    expect(onGoBack).not.toHaveBeenCalled()
  })

  it('writes nothing once the screen is unmounted, also when the phone hides the app after it', () => {
    const { editor, written } = createEditor('milk, eggs')
    const { wrapper } = mountLeave(() => editor)

    wrapper.unmount()
    hideApp()

    expect(written).toEqual([])
  })
})
