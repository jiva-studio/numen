/** One choice as a row: the current one marked with a ground and a check, a tap choosing another. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, userEvent, within } from 'storybook/test'
import ChoiceRow from './ChoiceRow.vue'

const meta: Meta = {
  title: 'Phone/Choice row',
  component: ChoiceRow,
  render: () => ({
    components: { ChoiceRow },
    setup: () => ({ chosen: ref('spade'), tools: [['spade', 'Spade'], ['rake', 'Rake'], ['hoe', 'Hoe']] }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ChoiceRow v-for="[id, name] in tools" :key="id" :title="name" :is-current="chosen === id" @choose="chosen = id" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** A tap moves the mark to the row tapped. */
export const MovesTheMark: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Rake' }))
    await expect(canvas.getByRole('button', { name: 'Rake' })).toHaveAttribute('aria-current', 'true')
    await expect(canvas.getByRole('button', { name: 'Spade' })).not.toHaveAttribute('aria-current')
  },
}
