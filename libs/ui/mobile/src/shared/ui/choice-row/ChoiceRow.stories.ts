/** One choice as a row: the current one marked with a ground and a check, a tap choosing another. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import ChoiceRow from './ChoiceRow.vue'

interface Knobs {
  onChoose?: (id: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Choice row',
  component: ChoiceRow,
  args: { onChoose: fn() },
  render: (args) => ({
    components: { ChoiceRow },
    setup: () => {
      const chosen = ref('spade')
      const choose = (id: string) => {
        chosen.value = id
        args.onChoose?.(id)
      }
      return { chosen, choose, tools: [['spade', 'Spade'], ['rake', 'Rake'], ['hoe', 'Hoe']] }
    },
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <ChoiceRow v-for="[id, name] in tools" :key="id" :title="name" :is-current="chosen === id" @choose="choose(id)" />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap moves the mark to the row tapped. */
export const MovesTheMark: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Rake' }))
    await expect(args.onChoose).toHaveBeenCalledWith('rake')
    await expect(canvas.getByRole('button', { name: 'Rake' })).toHaveAttribute('aria-current', 'true')
    await expect(canvas.getByRole('button', { name: 'Spade' })).not.toHaveAttribute('aria-current')
  },
}
