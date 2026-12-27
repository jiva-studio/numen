/** A ground that fills a box to a percent with a slow wave, in a small square and in a wide card. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect } from 'storybook/test'
import WaveFill from './WaveFill.vue'

interface Knobs {
  percent: number
}

const BOX =
  'position: relative; display: grid; place-items: center; background: var(--numen-raised); font-weight: var(--numen-weight-semibold)'

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Wave fill',
  component: WaveFill,
  argTypes: { percent: { control: { type: 'range', min: 0, max: 100, step: 1 } } },
  args: { percent: 50 },
  render: (args) => ({
    components: { WaveFill },
    setup: () => ({ args, BOX }),
    template: `
      <div style="display: grid; gap: 1rem; padding: 1rem; max-inline-size: 24rem">
        <div :style="BOX" style="inline-size: 3rem; block-size: 3rem; border-radius: var(--numen-radius-sheet-row)">
          <WaveFill :percent="args.percent" />
          <span style="position: relative">{{ args.percent }}</span>
        </div>
        <div :style="BOX" style="block-size: 11rem; border-radius: var(--numen-radius-sheet)">
          <WaveFill :percent="args.percent" />
          <span style="position: relative">{{ args.percent }} l of 100 l</span>
        </div>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Half full, in the accent colour; a screen reader does not hear the wave. */
export const Half: Story = {
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelector('.wave-fill')).toHaveAttribute('aria-hidden', 'true')
  },
}

/** Nothing is drawn. */
export const Empty: Story = { args: { percent: 0 } }

/** The least percent with the warning colour. */
export const High: Story = { args: { percent: 75 } }

/** The surface is over the top edge, and the box is filled whole. */
export const Full: Story = { args: { percent: 100 } }
