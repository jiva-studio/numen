import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { EmptyState } from '../empty-state'
import ScrollPane from './ScrollPane.vue'

interface Knobs {
  onScroll: (offset: number) => void
}

const meta: Meta<Knobs> = {
  title: 'Phone/Scroll pane',
  component: ScrollPane,
  args: { onScroll: fn() },
  render: (args) => ({
    components: { ScrollPane },
    setup: () => ({ args }),
    template: `
      <ScrollPane style="block-size: 12rem" @scroll="args.onScroll($event)">
        <template #head><h2>Field notes</h2></template>
        <p v-for="day in 20" :key="day">Day {{ day }}</p>
        <button type="button">Open journal</button>
      </ScrollPane>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

export const KeepsTheHeadingVisible: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    const button = canvas.getByRole('button', { name: 'Open journal' })
    button.scrollIntoView({ block: 'nearest' })
    await userEvent.click(button)
    await waitFor(() => expect(args.onScroll).toHaveBeenCalled())
    await expect(canvas.getByRole('heading', { name: 'Field notes' })).toBeVisible()
  },
}

export const CentresAnEmptyState: Story = {
  render: () => ({
    components: { EmptyState, ScrollPane },
    template: `
      <ScrollPane style="block-size: 24rem" data-testid="pane">
        <EmptyState title="No notes in this vault" />
      </ScrollPane>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const pane = canvas.getByTestId('pane').getBoundingClientRect()
    const title = canvas.getByText('No notes in this vault').getBoundingClientRect()
    await expect(title.top + title.height / 2).toBeCloseTo(pane.top + pane.height / 2, 0)
  },
}
