/** A long list of choices narrowed by a field above it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, within } from 'storybook/test'
import SearchableChoices from './SearchableChoices.vue'

const SEEDS = ['Basil', 'Beans', 'Beetroot', 'Carrot', 'Chard', 'Dill', 'Garlic', 'Kale', 'Leek', 'Peas'].map(
  (text) => ({ id: text.toLowerCase(), text }),
)

const meta: Meta = {
  title: 'Phone/Searchable choices',
  component: SearchableChoices,
  render: () => ({
    components: { SearchableChoices },
    setup: () => ({ seeds: SEEDS, current: ref('kale') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SearchableChoices v-model="current" label="Find a seed" :items="seeds" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** Typed words narrow the list; a tap marks the chosen item. */
export const NarrowsAndChooses: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.type(canvas.getByRole('searchbox', { name: 'Find a seed' }), 'be')
    await expect(canvas.getAllByRole('button')).toHaveLength(2)
    await userEvent.click(canvas.getByRole('button', { name: 'Beans' }))
    await expect(canvas.getByRole('button', { name: 'Beans' })).toHaveAttribute('aria-current', 'true')
  },
}
