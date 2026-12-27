/** Choices of one setting side by side, the chosen one on a sliding thumb. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref } from 'vue'
import { expect, fn, userEvent, within } from 'storybook/test'
import { LONG } from '@/shared/fixtures/prose'
import SegmentedControl from './SegmentedControl.vue'
import type { Segment } from './SegmentedControl.types'

interface Knobs {
  segments: readonly Segment[]
  chosen: string
  onChoose?: (id: string) => void
}

const PERIODS: readonly Segment[] = [
  { id: 'weekly', text: 'Weekly' },
  { id: 'seasonal', text: 'Seasonal', badge: 'Save 20%' },
]

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Rows/Segmented control',
  component: SegmentedControl,
  args: { segments: PERIODS, chosen: 'weekly', onChoose: fn() },
  render: (args) => ({
    components: { SegmentedControl },
    setup: () => ({ args, chosen: ref(args.chosen) }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem">
        <SegmentedControl v-model="chosen" :segments="args.segments" label="Watering"
          @update:model-value="args.onChoose?.($event)" />
        <p data-testid="chosen">{{ chosen }}</p>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** A tap on the other segment chooses it. */
export const ChoosesByTap: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('radio', { name: /Seasonal/ }))
    await expect(args.onChoose).toHaveBeenCalledWith('seasonal')
    await expect(canvas.getByRole('radio', { name: /Seasonal/ })).toBeChecked()
    await expect(canvas.getByTestId('chosen')).toHaveTextContent('seasonal')
  },
}

/** The arrow keys move to the next segment and choose it. */
export const ChoosesWithTheArrows: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    canvas.getByRole('radio', { name: 'Weekly' }).focus()
    await userEvent.keyboard('{ArrowRight}')
    await expect(canvas.getByRole('radio', { name: /Seasonal/ })).toBeChecked()
  },
}

/** Three segments share the width. */
export const Three: Story = {
  args: {
    segments: [
      { id: 'dawn', text: 'Dawn' },
      { id: 'noon', text: 'Noon' },
      { id: 'dusk', text: 'Dusk' },
    ],
    chosen: 'noon',
  },
}

/** Words that do not fit a segment are cut, and the other segment keeps its half. */
export const FarTooLong: Story = {
  args: {
    segments: [
      { id: 'one', text: LONG },
      { id: 'two', text: 'Seasonal' },
    ],
  },
}
