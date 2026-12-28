/** The strip above a text file whose text is not saved: the reason, and the ways out of it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { onMounted, shallowRef } from 'vue'
import { asFailure, type EditorSettings, type ReaderTabState } from '@numen/plugin-sdk'
import TextEditor from './TextEditor.vue'
import type { TextEditorDeps } from '../model/useTextTab'
import { createRecordedBuffers } from '../../testing/recordedBuffers'
import { FAILURE_WORDS, WORDS, type TextFileFailure } from '../../words'

const EDITED = 'Milk\nBread\nEggs\n'

const createDeps = (buffers: TextEditorDeps['buffers']): TextEditorDeps => ({
  files: {
    readText: async () => asFailure('unreachable'),
    writeText: async () => asFailure('unreachable'),
  },
  buffers,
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
  /** Why the text is not saved, and nothing where the file was removed. */
  failure: TextFileFailure | null
}

const meta: Meta<Knobs> = {
  title: 'Plugins/Text Editor/Text not saved',
  component: TextEditor,
  parameters: { layout: 'fullscreen' },
  render: (args) => ({
    components: { TextEditor },
    setup: () => {
      const recorded = createRecordedBuffers()
      onMounted(() => {
        recorded.getEditor().replaceText(EDITED)
        recorded.setState({
          status: args.failure ? 'stuck' : 'gone',
          error: args.failure,
          hasUnsavedText: true,
        })
      })
      return { state: createState(), deps: createDeps(recorded) }
    },
    template: `
      <div class="numen" style="height:20rem;background:var(--numen-surface)">
        <TextEditor :state="state" :deps="deps" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const findStrip = (canvasElement: HTMLElement): Promise<HTMLElement> =>
  within(canvasElement).findByRole('alert')

/** A write that failed: the reason, and the version on disk in place of the text. */
export const SaveFailed: Story = {
  args: { failure: 'readOnly' },
  play: async ({ canvasElement }) => {
    const strip = await findStrip(canvasElement)
    await expect(strip).toHaveTextContent(FAILURE_WORDS.readOnly)
    await expect(within(strip).getByRole('button', { name: WORDS.take })).toBeVisible()
    await expect(within(canvasElement).getByRole('textbox', { name: 'Text' })).toBeVisible()
  },
}

/** A file that was removed: it is created again with the text, or the text is given up. */
export const FileRemoved: Story = {
  args: { failure: null },
  play: async ({ canvasElement }) => {
    const strip = await findStrip(canvasElement)
    await expect(strip).toHaveTextContent(WORDS.gone)
    const buttons = within(strip).getAllByRole('button')
    await expect(buttons.map((one) => one.textContent?.trim())).toEqual([
      WORDS.makeAgain,
      WORDS.take,
    ])
  },
}
