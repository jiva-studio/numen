/** The strip above a text file whose text is not saved: the reason, and the ways out of it. */
import { EditorView } from '@codemirror/view'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { shallowRef } from 'vue'
import {
  asFailure,
  asValue,
  type EditorSettings,
  type FileFailure,
  type ReaderTabState,
} from '@numen/plugin-sdk'
import TextEditor from './TextEditor.vue'
import type { TextEditorDeps } from '../model/useTextTab'
import { FAILURE_WORDS, WORDS } from '../../words'

const SAVED = 'Milk\nBread\n'
const EDITED = `${SAVED}Eggs\n`

/** A file whose every write fails for `failure`. */
const createDeps = (failure: FileFailure): TextEditorDeps => ({
  files: {
    readText: async () => asValue({ text: SAVED, at: 'at-1' }),
    writeText: async () => asFailure<FileFailure>(failure),
  },
  buffers: undefined,
  events: { onVaultChange: () => ({ dispose: () => undefined }) },
  settings: shallowRef<EditorSettings>({ lineNumbers: false, softWrap: true }),
})

const createState = (): ReaderTabState => ({
  path: 'lists/shopping.txt',
  title: 'shopping.txt',
  selector: null,
  ranges: null,
  savePlace: () => undefined,
  reportPlace: () => undefined,
})

interface Knobs {
  failure: FileFailure
}

const meta: Meta<Knobs> = {
  title: 'Plugins/Text Editor/Text not saved',
  component: TextEditor,
  parameters: { layout: 'fullscreen' },
  render: (args) => ({
    components: { TextEditor },
    setup: () => ({ state: createState(), deps: createDeps(args.failure) }),
    template: `
      <div class="numen" style="height:20rem;background:var(--numen-surface)">
        <TextEditor :state="state" :deps="deps" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const editText = async (canvasElement: HTMLElement): Promise<HTMLElement> => {
  const editor = await waitFor(() => {
    const element = canvasElement.querySelector<HTMLElement>('.cm-editor')
    const view = element ? EditorView.findFromDOM(element) : null
    if (!view) throw new Error('the editor is not drawn')
    return view
  })
  editor.dispatch({ changes: { from: editor.state.doc.length, insert: 'Eggs\n' } })
  return within(canvasElement).findByRole('alert', {}, { timeout: 5_000 })
}

const getText = (canvasElement: HTMLElement): string | undefined => {
  const element = canvasElement.querySelector<HTMLElement>('.cm-editor')
  return element ? EditorView.findFromDOM(element)?.state.doc.toString() : undefined
}

/** A write that failed: the reason, and the version on disk in place of the text. */
export const SaveFailed: Story = {
  args: { failure: 'readOnly' },
  play: async ({ canvasElement }) => {
    const strip = await editText(canvasElement)
    await expect(strip).toHaveTextContent(FAILURE_WORDS.readOnly)
    await expect(within(strip).getByRole('button', { name: WORDS.take })).toBeVisible()
    await expect(getText(canvasElement)).toBe(EDITED)
  },
}

/** A file that was removed: it is created again with the text, or the text is given up. */
export const FileRemoved: Story = {
  args: { failure: 'notFound' },
  play: async ({ canvasElement }) => {
    const strip = await editText(canvasElement)
    await expect(strip).toHaveTextContent(WORDS.gone)
    const buttons = within(strip).getAllByRole('button')
    await expect(buttons.map((one) => one.textContent?.trim())).toEqual([
      WORDS.makeAgain,
      WORDS.take,
    ])
  },
}

/** The person gives the text up: the editor shows the version on disk, and the strip goes. */
export const DiskVersionUsed: Story = {
  args: { failure: 'readOnly' },
  play: async ({ canvasElement }) => {
    const strip = await editText(canvasElement)
    await userEvent.click(within(strip).getByRole('button', { name: WORDS.take }))

    await waitFor(() => expect(within(canvasElement).queryByRole('alert')).toBeNull())
    await expect(getText(canvasElement)).toBe(SAVED)
  },
}
