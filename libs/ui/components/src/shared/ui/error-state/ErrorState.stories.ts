/**
 * The state a pane shows when its content cannot be opened.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import ErrorState from './ErrorState.vue'

const meta = {
  title: 'Components/Common/Feedback/Error state',
  component: ErrorState,
  parameters: {
    layout: 'fullscreen',
    docs: {
      description: {
        component:
          'A tab that cannot open its content says so with an icon and a message, in the ' +
          'middle of the room it was given, and the words carry the meaning without the colour.',
      },
    },
  },
  render: (args) => ({
    components: { ErrorState },
    setup: () => ({ args }),
    template: `
      <div class="numen" style="block-size:320px;background:var(--numen-surface)">
        <ErrorState v-bind="args" />
      </div>
    `,
  }),
} satisfies Meta<typeof ErrorState>

export default meta
type Story = StoryObj<typeof meta>

/** A message alone. */
export const MissingNote: Story = {
  args: { message: 'There is no note at Notes/Reef.md' },
}

/** A heading above the message. */
export const WithHeading: Story = {
  args: { heading: 'Could not restore this tab', message: 'The saved state is unreadable.' },
}

/** The action offers another attempt to load the pane. */
export const WithRetry: Story = {
  args: { message: 'The list could not load.', retryLabel: 'Retry', onRetry: fn() },
  play: async ({ args, canvasElement }) => {
    const alert = within(canvasElement).getByRole('alert')
    await userEvent.click(within(alert).getByRole('button', { name: 'Retry' }))
    await expect(args.onRetry).toHaveBeenCalledTimes(1)
  },
}
