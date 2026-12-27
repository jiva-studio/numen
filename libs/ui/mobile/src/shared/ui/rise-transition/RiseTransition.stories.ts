/** A card that rises above the floating bar and is swapped for another. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import RiseTransition from './RiseTransition.vue'

const meta: Meta = {
  title: 'Components/Phone/Messages/Rise transition',
  component: RiseTransition,
  render: () => ({
    components: { RiseTransition },
    setup: () => ({ card: ref('Results') }),
    template: `
      <div style="display: grid; gap: 1rem; padding: 1rem; max-inline-size: 22rem">
        <button type="button" @click="card = card === 'Results' ? 'Parent, Child or Jump' : 'Results'">Swap</button>
        <RiseTransition mode="out-in">
          <section :key="card" class="card-numen" style="padding: 1rem">{{ card }}</section>
        </RiseTransition>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** A tap on Swap sinks one card and raises the other. */
export const ARiseTransition: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Swap' }))
    const card = await canvas.findByText('Parent, Child or Jump')
    await waitFor(() => expect(card).toBeVisible())
  },
}
