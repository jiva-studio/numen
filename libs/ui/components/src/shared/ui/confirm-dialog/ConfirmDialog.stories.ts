/**
 * Every situation a confirmation dialog has to survive. Also the test corpus: each story is run
 * in a browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import ConfirmDialog from './ConfirmDialog.vue'
import { LONG, RUSSIAN } from '@/shared/fixtures/prose'

interface Knobs {
  text: string
  tone: 'danger' | 'default'
  onConfirm: () => void
  onCancel: () => void
  onSecondary: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Common/Overlays/Confirm dialog',
  component: ConfirmDialog,
  parameters: { layout: 'fullscreen' },
  argTypes: {
    text: { control: 'text' },
    tone: { control: 'inline-radio', options: ['danger', 'default'] },
  },
  args: {
    text: 'Delete the page? It is removed from this machine.',
    tone: 'danger',
    onConfirm: fn(),
    onCancel: fn(),
    onSecondary: fn(),
  },
  render: (args) => ({
    components: { ConfirmDialog },
    setup: () => ({ args }),
    template: `<ConfirmDialog :text="args.text" :tone="args.tone" label="Delete page" close-label="Close" @confirm="args.onConfirm" @cancel="args.onCancel" confirm-text="Delete" cancel-text="Cancel" />`,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A dangerous question: the confirm button is drawn as a danger button. */
export const Danger: Story = {
  play: async () => {
    const canvas = within(document.body)
    await expect(canvas.getByRole('button', { name: 'Cancel' })).toHaveFocus()
    await userEvent.tab()
    await expect(canvas.getByRole('button', { name: 'Delete' })).toHaveFocus()
  },
}

/** A question without harm in it. */
export const Default: Story = { args: { tone: 'default', text: 'Open the page in the browser?' } }

/** A question in another script and far longer than anything asked. */
export const AwkwardText: Story = { args: { text: `${RUSSIAN} ${LONG}` } }

/** Pressing the confirm button emits `confirm` and not `cancel`. */
export const Confirming: Story = {
  tags: ['behavior'],
  play: async ({ args }) => {
    await userEvent.click(within(document.body).getByRole('button', { name: 'Delete' }))
    await expect(args.onConfirm).toHaveBeenCalledTimes(1)
    await expect(args.onCancel).not.toHaveBeenCalled()
  },
}

/** A third action at the start of the row leaves the question open. */
export const WithSecondaryAction: Story = {
  render: (args) => ({
    components: { ConfirmDialog },
    setup: () => ({ args }),
    template: `<ConfirmDialog :text="args.text" :tone="args.tone" label="Delete page" close-label="Close" @confirm="args.onConfirm" @cancel="args.onCancel" @secondary="args.onSecondary" confirm-text="Delete" cancel-text="Cancel" secondary-text="Show the page" />`,
  }),
  play: async ({ args }) => {
    const canvas = within(document.body)
    await userEvent.click(canvas.getByRole('button', { name: 'Show the page' }))
    await expect(args.onSecondary).toHaveBeenCalledTimes(1)
    await expect(canvas.getByRole('alertdialog')).toBeVisible()
  },
}
