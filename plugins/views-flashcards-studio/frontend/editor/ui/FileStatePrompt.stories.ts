/** The strip above a deck or a card model whose edits are not saved: the reason, and the ways out of it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import FileStatePrompt from './FileStatePrompt.vue'
import { t } from '../../lib/t'

interface Knobs {
  errorMessage: string
  isGone: boolean
  hasUnsavedText: boolean
  onKeep: () => void
  onTake: () => void
}

const meta: Meta<Knobs> = {
  title: 'Plugins/Flashcards Studio/File not saved',
  component: FileStatePrompt,
  parameters: { layout: 'fullscreen' },
  args: { errorMessage: '', isGone: false, hasUnsavedText: true, onKeep: fn(), onTake: fn() },
  render: (args) => ({
    components: { FileStatePrompt },
    setup: () => ({ args }),
    template: `
      <div class="numen" style="background:var(--numen-surface)">
        <FileStatePrompt
          :error-message="args.errorMessage"
          :is-gone="args.isGone"
          :has-unsaved-text="args.hasUnsavedText"
          @keep="args.onKeep"
          @take="args.onTake"
        />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A write that failed: the reason, and the version on disk in place of the edits. */
export const SaveFailed: Story = {
  args: { errorMessage: t('file.notSaved') },
  play: async ({ args, canvasElement }) => {
    const strip = within(canvasElement).getByRole('alert')
    await expect(strip).toHaveTextContent(t('file.notSaved'))
    await userEvent.click(within(strip).getByRole('button', { name: t('file.takeDisk') }))
    await expect(args.onTake).toHaveBeenCalledOnce()
  },
}

/** A file that was removed: it is created again with the edits, or the edits are given up. */
export const FileRemoved: Story = {
  args: { isGone: true },
  play: async ({ args, canvasElement }) => {
    const strip = within(canvasElement).getByRole('status')
    await expect(strip).toHaveTextContent(t('file.gone'))
    await userEvent.click(within(strip).getByRole('button', { name: t('file.recreate') }))
    await expect(args.onKeep).toHaveBeenCalledOnce()
    await userEvent.click(within(strip).getByRole('button', { name: t('file.takeDisk') }))
    await expect(args.onTake).toHaveBeenCalledOnce()
  },
}

/** A file that was not read has no edits to give up. */
export const NotRead: Story = {
  args: { errorMessage: t('file.notRead'), hasUnsavedText: false },
  play: async ({ canvasElement }) => {
    const strip = within(canvasElement).getByRole('alert')
    await expect(strip).toHaveTextContent(t('file.notRead'))
    await expect(within(strip).queryByRole('button')).toBeNull()
  },
}
