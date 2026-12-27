/**
 * The empty block: what a card shows in place of its rows.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { CloudOff, SearchX } from '@lucide/vue'
import { expect, within } from 'storybook/test'
import { Button } from '../button'
import { IslandCard } from '../island-card'
import EmptyBlock from './EmptyBlock.vue'

const meta = {
  title: 'Components/Common/Feedback/Empty block',
  component: EmptyBlock,
  parameters: {
    docs: {
      description: {
        component:
          'A card with nothing to list says so with an icon, one title, a short sentence ' +
          'and, where there is a way out, one action. It is only the content: the card around ' +
          'it is the island card the rows would have been in.',
      },
    },
  },
  render: (args) => ({
    components: { EmptyBlock, IslandCard },
    setup: () => ({ args }),
    template: `
      <div class="numen" style="max-inline-size:28rem;padding:1rem;background:var(--numen-surface)">
        <IslandCard title="Vaults">
          <EmptyBlock v-bind="args" />
        </IslandCard>
      </div>
    `,
  }),
} satisfies Meta<typeof EmptyBlock>

export default meta
type Story = StoryObj<typeof meta>

/** A title and a sentence, and one action below. */
export const WithAction: Story = {
  args: { icon: CloudOff, title: 'No vaults yet', text: 'Add a vault to keep it in sync.' },
  render: (args) => ({
    components: { EmptyBlock, IslandCard, Button },
    setup: () => ({ args }),
    template: `
      <div class="numen" style="max-inline-size:28rem;padding:1rem;background:var(--numen-surface)">
        <IslandCard title="Vaults">
          <EmptyBlock v-bind="args"><Button>Add a vault</Button></EmptyBlock>
        </IslandCard>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)

    await expect(canvas.getByRole('heading', { name: 'No vaults yet' })).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Add a vault' })).toBeVisible()
  },
}

/** A title alone. */
export const TitleOnly: Story = {
  args: { icon: SearchX, title: 'Nothing matches' },
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement).getByRole('heading', { name: 'Nothing matches' }),
    ).toBeVisible()
  },
}
