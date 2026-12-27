/** A long list of choices narrowed by a field above it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import SearchableChoices from './SearchableChoices.vue'

const SEEDS = ['Basil', 'Beans', 'Beetroot', 'Carrot', 'Chard', 'Dill', 'Garlic', 'Kale', 'Leek', 'Peas'].map(
  (text) => ({ id: text.toLowerCase(), text, isDisabled: text === 'Garlic' }),
)

interface Knobs {
  onChoose?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Searchable choices',
  component: SearchableChoices,
  args: { onChoose: fn() },
  render: (args) => ({
    components: { SearchableChoices },
    setup: () => ({ args, seeds: SEEDS, current: ref('kale') }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SearchableChoices v-model="current" label="Find a seed" :items="seeds"
          @update:model-value="args.onChoose?.($event)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Typed words narrow the list; a tap marks the chosen item. */
export const NarrowsAndChooses: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.type(canvas.getByRole('searchbox', { name: 'Find a seed' }), 'be')
    await expect(canvas.getAllByRole('button')).toHaveLength(2)
    await userEvent.click(canvas.getByRole('button', { name: 'Beans' }))
    await expect(args.onChoose).toHaveBeenCalledWith('beans')
    await expect(canvas.getByRole('button', { name: 'Beans' })).toHaveAttribute('aria-current', 'true')
  },
}

/** An item that cannot be chosen stays unchosen when it is tapped. */
export const KeepsADisabledItem: Story = {
  tags: ['behavior'],
  play: async ({ args, canvasElement }) => {
    const garlic = within(canvasElement).getByRole('button', { name: 'Garlic' })
    await expect(garlic).toBeDisabled()
    await userEvent.click(garlic, { pointerEventsCheck: 0 })
    await expect(args.onChoose).not.toHaveBeenCalled()
    await expect(garlic).not.toHaveAttribute('aria-current')
  },
}
