/**
 * Every situation a bar chip with a panel has to survive. Also the test corpus: each story is run in
 * a browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import Popover from './Popover.vue'

const meta = {
  title: 'Components/Common/Overlays/Popover',
  component: Popover,
  parameters: { layout: 'fullscreen' },
  args: { title: 'Running plugins', label: '3 plugins run', tone: 'neutral' },
  argTypes: { tone: { control: 'inline-radio', options: ['neutral', 'accent', 'alarm'] } },
  render: (args) => ({
    components: { Popover },
    setup: () => ({ args }),
    template: `
      <div style="display:flex;align-items:center;justify-content:flex-end;block-size:2rem;background:var(--numen-titlebar);border-bottom:1px solid var(--numen-rule);color:var(--numen-ink);font-family:var(--numen-font-sans)">
        <Popover v-bind="args">
          <template #trigger>3 plugins</template>
          <template #default="{ close }">
            <div style="inline-size:16rem;padding:0.75rem">
              <p style="margin:0 0 0.5rem">Three plugins run.</p>
              <button type="button" @click="close">Close</button>
            </div>
          </template>
        </Popover>
      </div>
    `,
  }),
} satisfies Meta<typeof Popover>

export default meta
type Story = StoryObj<typeof meta>

/** The panel opens under the chip, and the chip says it is expanded. */
export const Opens: Story = {
  play: async ({ canvasElement }) => {
    const chip = within(canvasElement).getByRole('button', { name: '3 plugins run' })
    await userEvent.click(chip)
    await waitFor(() => expect(within(canvasElement).getByRole('dialog')).toBeVisible())
    await expect(chip).toHaveAttribute('aria-expanded', 'true')
  },
}

/** Escape closes the panel wherever the focus is. */
export const ClosesOnEscape: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: '3 plugins run' }))
    await waitFor(() => expect(within(canvasElement).getByRole('dialog')).toBeVisible())
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(within(canvasElement).queryByRole('dialog')).toBeNull())
  },
}

/** A press elsewhere in the window closes it. */
export const ClosesOnOutsidePress: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: '3 plugins run' }))
    await waitFor(() => expect(within(canvasElement).getByRole('dialog')).toBeVisible())
    await userEvent.click(canvasElement.ownerDocument.body)
    await waitFor(() => expect(within(canvasElement).queryByRole('dialog')).toBeNull())
  },
}

/** Its content closes it through the function it is given. */
export const ClosesFromInside: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: '3 plugins run' }))
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Close' }))
    await waitFor(() => expect(within(canvasElement).queryByRole('dialog')).toBeNull())
  },
}

/** The chip says when its panel opens and when it closes. */
export const SaysOpenAndClose: Story = {
  tags: ['behavior'],
  args: { onOpen: fn(), onClose: fn() },
  play: async ({ args, canvasElement }) => {
    const chip = within(canvasElement).getByRole('button', { name: '3 plugins run' })
    await userEvent.click(chip)
    await waitFor(() => expect(args.onOpen).toHaveBeenCalledTimes(1))
    await userEvent.click(chip)
    await waitFor(() => expect(args.onClose).toHaveBeenCalledTimes(1))
  },
}

/** The tooltip of the chip shows its name while the panel is closed. */
export const NamesItself: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    await userEvent.hover(within(canvasElement).getByRole('button', { name: '3 plugins run' }))
    await waitFor(() =>
      expect(canvasElement.ownerDocument.querySelector('[role="tooltip"]')).not.toBeNull(),
    )
  },
}

/** The chip on the accent ground. */
export const Accent: Story = { args: { tone: 'accent', label: 'Update available' } }

/** The chip of a failure. */
export const Alarm: Story = { args: { tone: 'alarm', label: '2 failed' } }
