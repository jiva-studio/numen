import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref, type Component } from 'vue'
import { EditorView } from '@codemirror/view'
import { NOTE_EDITOR, type FileConflict, type NoteTabState } from '@numen/plugin-sdk'
import { createNoteEditorView } from './noteEditorView'
import { createNoteEditorEnvironment } from '../model/createNoteEditorEnvironment'
import { createEditorSettingsContext } from '../testing/editorSettings'

const environment = createNoteEditorEnvironment(
  createEditorSettingsContext({ lineNumbers: false, softWrap: true }).context.settings,
  undefined,
)

let wrapper: VueWrapper | null = null

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

/** The host's store of the note Shed.md, recording what the view asks of it. */
function createStoredNote(body = 'A bell over the door.\n') {
  const calls: string[] = []
  const fileConflict = ref<FileConflict>(null)
  const errorMessage = ref('')
  const state: NoteTabState = {
    path: 'Shed.md',
    body: ref(body),
    isLoading: ref(false),
    errorMessage,
    fileConflict,
    updateBody: (text) => calls.push(`update ${text}`),
    save: () => calls.push('save'),
    keepMine: () => calls.push('keep'),
    takeFile: () => calls.push('take'),
  }
  return { state, calls, fileConflict, errorMessage }
}

const open = async (state: NoteTabState) => {
  const view = createNoteEditorView(environment)
  wrapper = mount(view.component as Component, {
    props: { context: { path: state.path }, state },
    attachTo: document.body,
  })
  await flushPromises()
  const editor = EditorView.findFromDOM(wrapper.element.querySelector('.cm-editor') as HTMLElement)
  if (!editor) throw new Error('no editor drawn')
  return editor
}

describe('createNoteEditorView', () => {
  it('declares the note-editor capability', () => {
    expect(createNoteEditorView(environment).capability).toBe(NOTE_EDITOR)
  })

  it('shows the note the host keeps for the path of its context', async () => {
    const { state } = createStoredNote()

    const editor = await open(state)

    expect(editor.state.doc.toString()).toBe('A bell over the door.\n')
  })

  it('passes an edit to the host store of the note', async () => {
    const { state, calls } = createStoredNote()
    const editor = await open(state)

    editor.dispatch({ changes: { from: 0, insert: 'Rain. ' } })
    await flushPromises()

    expect(calls).toContain('update Rain. A bell over the door.\n')
  })

  it('offers keep-mine and take-file when the host reports the file changed on disk', async () => {
    const { state, calls, fileConflict } = createStoredNote()
    await open(state)

    fileConflict.value = 'stale'
    await flushPromises()
    const answers = wrapper!.get('[role="alert"]').findAll('button')
    await answers[0]!.trigger('click')
    await answers[1]!.trigger('click')

    expect(answers.map((one) => one.text())).toStrictEqual(['Keep my version', 'Use disk version'])
    expect(calls.filter((one) => one === 'keep' || one === 'take')).toStrictEqual(['keep', 'take'])
  })

  it('shows why the host could not read or write the note', async () => {
    const { state, errorMessage } = createStoredNote()
    await open(state)

    errorMessage.value = 'The note is too large to edit here.'
    await flushPromises()

    expect(wrapper!.get('[role="alert"]').text()).toContain('The note is too large to edit here.')
  })
})
