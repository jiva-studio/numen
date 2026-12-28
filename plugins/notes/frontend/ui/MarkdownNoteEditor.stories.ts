/** The strip above a note whose text is not saved: the reason, and the ways out of it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import { ref } from 'vue'
import type { NoteTabState } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './MarkdownNoteEditor.vue'
import { createNoteEditorEnvironment } from '../model/createNoteEditorEnvironment'
import { t } from '../lib/t'

const ENVIRONMENT = createNoteEditorEnvironment(
  {
    getEditor: () => ({ lineNumbers: false, softWrap: true }),
    onEditorChange: () => ({ dispose: () => undefined }),
  },
  undefined,
)

const NOT_SAVED = 'Vault unreachable, note not saved.'

interface Knobs {
  errorMessage: string
  isGone: boolean
  takeFile: () => void
}

const createState = (args: Knobs): NoteTabState => ({
  path: 'Tide tables.md',
  body: ref('# Tide tables\n\nThe ebb starts an hour after noon.\n'),
  isLoading: ref(false),
  errorMessage: ref(args.errorMessage),
  fileConflict: ref(args.isGone ? 'gone' : null),
  hasUnsavedText: ref(true),
  updateBody: () => undefined,
  save: () => undefined,
  keepMine: () => undefined,
  takeFile: args.takeFile,
})

const meta: Meta<Knobs> = {
  title: 'Plugins/Notes/Note not saved',
  component: MarkdownNoteEditor,
  parameters: {
    layout: 'fullscreen',
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  args: { errorMessage: '', isGone: false, takeFile: fn() },
  render: (args) => ({
    components: { MarkdownNoteEditor },
    setup: () => ({ state: createState(args), environment: ENVIRONMENT }),
    template: `
      <div class="numen" style="height:20rem;background:var(--numen-surface)">
        <MarkdownNoteEditor :path="state.path" :state="state" :environment="environment" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A write that failed: the reason, and the version on disk in place of the text. */
export const SaveFailed: Story = {
  args: { errorMessage: NOT_SAVED },
  play: async ({ args, canvasElement }) => {
    const strip = await within(canvasElement).findByRole('alert')
    await expect(strip).toHaveTextContent(NOT_SAVED)
    await userEvent.click(within(strip).getByRole('button', { name: t('conflict.take') }))
    await expect(args.takeFile).toHaveBeenCalledOnce()
  },
}

/** A note that was removed: it is created again with the text, or the text is given up. */
export const NoteRemoved: Story = {
  args: { isGone: true },
  play: async ({ args, canvasElement }) => {
    const strip = await within(canvasElement).findByRole('alert')
    await expect(strip).toHaveTextContent(t('conflict.gone'))
    await expect(within(strip).getByRole('button', { name: t('conflict.makeAgain') })).toBeVisible()
    await userEvent.click(within(strip).getByRole('button', { name: t('conflict.take') }))
    await expect(args.takeFile).toHaveBeenCalledOnce()
  },
}
