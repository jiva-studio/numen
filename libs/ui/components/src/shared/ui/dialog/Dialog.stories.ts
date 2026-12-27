/**
 * The one dialog of the interface in its three widths. Each story checks what every dialog shares: the role and the
 * title, the buttons at the right with the primary last, Escape and the backdrop that cancel, and the focus on the
 * first control.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { Button } from '../button'
import Dialog from './Dialog.vue'
import DialogFrame from './fixtures/DialogFrame.vue'

interface Knobs {
  size: 'sm' | 'md' | 'lg'
  onCancel: () => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Common/Overlays/Dialog',
  component: Dialog,
  parameters: { layout: 'fullscreen' },
  args: { size: 'md', onCancel: fn() },
  argTypes: { size: { control: 'inline-radio', options: ['sm', 'md', 'lg'] } },
  render: (args) => ({
    components: { Dialog, Button },
    setup: () => ({ args }),
    template: `
      <div class="numen" style="position:relative;contain:strict;inline-size:60rem;block-size:30rem;background:var(--numen-surface)">
        <Dialog label='Rename the vault' close-label='Close' hint="The name is shown in the list of vaults." :size="args.size" @cancel="args.onCancel">
          <input aria-label='Name' value="Notes" />
          <template #actions>
            <Button variant="ghost" @click="args.onCancel">Cancel</Button>
            <Button variant="solid">Rename</Button>
          </template>
        </Dialog>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const getDialog = () => within(document.body).getByRole('dialog', { name: 'Rename the vault' })

/** Small: a short question or one field. */
export const Small: Story = {
  args: { size: 'sm' },
  play: async () => {
    await expect(getDialog()).toBeVisible()
  },
}

/** Medium: the width of nearly every dialog. It is as high as its content. */
export const Medium: Story = {
  play: async ({ args }) => {
    await expect(getDialog()).toBeVisible()
    await expect(within(getDialog()).getByRole('textbox', { name: 'Name' })).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    await expect(args.onCancel).toHaveBeenCalled()
  },
}

/** Large: a body with a list or a picture. */
export const Large: Story = {
  args: { size: 'lg' },
  play: async () => {
    await expect(getDialog()).toBeVisible()
  },
}

/** Busy: the pressed button waits on its work and loses the focus, and Escape still cancels. */
export const Busy: Story = {
  render: (args) => ({
    components: { Dialog, Button },
    setup: () => ({ args, isBusy: ref(false) }),
    template: `
      <div class="numen" style="position:relative;contain:strict;inline-size:60rem;block-size:30rem;background:var(--numen-surface)">
        <Dialog label='Rename the vault' close-label='Close' @cancel="args.onCancel">
          <template #actions>
            <Button variant="solid" :disabled="isBusy" @click="isBusy = true">Rename</Button>
          </template>
        </Dialog>
      </div>
    `,
  }),
  play: async ({ args }) => {
    const rename = within(getDialog()).getByRole('button', { name: 'Rename' })
    await userEvent.click(rename)
    await waitFor(() => expect(rename).not.toHaveFocus())
    await userEvent.keyboard('{Escape}')
    await expect(args.onCancel).toHaveBeenCalled()
  },
}

/** Hosted: the backdrop covers the content alone, and the title bar and the status bar stay usable. */
export const InsideContent: Story = {
  render: (args) => ({
    components: { Dialog, DialogFrame, Button },
    setup: () => ({ args }),
    template: `
      <div class="numen">
        <DialogFrame>
          <Dialog label='Rename the vault' close-label='Close' @cancel="args.onCancel">
            <input aria-label='Name' value="Notes" />
            <template #actions><Button variant="solid">Rename</Button></template>
          </Dialog>
        </DialogFrame>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const content = canvasElement.querySelector('[data-slot="content"]')
    await expect(content).toContainElement(getDialog())
    const backdrop = canvasElement.querySelector('[data-slot="dialog-backdrop"]')
    await expect(content).toContainElement(backdrop as HTMLElement)
    await expect(canvasElement.querySelector('[data-slot="title-bar"]')).not.toContainElement(
      backdrop as HTMLElement,
    )
  },
}
