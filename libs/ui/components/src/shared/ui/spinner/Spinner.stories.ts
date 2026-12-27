/**
 * A mark saying more is on its way, on the grounds it is drawn on and beside
 * the text it takes its size from.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import Spinner from './Spinner.vue'

const meta = {
  title: 'Components/Common/Feedback/Spinner',
  component: Spinner,
  parameters: {
    layout: 'centered',
    docs: {
      description: {
        component:
          'Something is still filling and more of it is on its way. It says ' +
          'nothing about how much is left: what is coming is counted ' +
          'somewhere or it is not, and a length that guesses is worse than ' +
          'one making no claim. It takes the size of the line it is on ' +
          'and the colour of whatever it is in.',
      },
    },
  },
} satisfies Meta<typeof Spinner>

export default meta
type Story = StoryObj<typeof meta>

/** On its own, at the size of ordinary text. */
export const Playground: Story = {
  render: () => ({
    components: { Spinner },
    template: `
      <div class="numen" style="padding:24px;background:var(--numen-surface);color:var(--numen-ink);font:var(--numen-font-size)/var(--numen-line-height) var(--numen-font-sans)">
        <Spinner />
      </div>
    `,
  }),
}

/**
 * Beside the small print it belongs to, taking that print's size and colour
 * and not the size and colour of the text above it.
 */
export const AdjacentToAName: Story = {
  render: () => ({
    components: { Spinner },
    template: `
      <div class="numen" style="inline-size:280px;padding:24px;background:var(--numen-surface);color:var(--numen-ink);font-family:var(--numen-font-sans)">
        <p style="display:flex;align-items:center;gap:6px;margin:0 0 6px;color:var(--numen-edge-label);font-size:var(--numen-edge-label-size);letter-spacing:var(--numen-caps-tracking);text-transform:uppercase">
          <span>Meaning</span>
          <Spinner />
        </p>
        <p style="margin:0;font-size:var(--numen-font-size)">The arrow of time</p>
      </div>
    `,
  }),
}

/** On a filled background, where it must be legible against the color beneath it. */
export const OnAFilledBackground: Story = {
  render: () => ({
    components: { Spinner },
    template: `
      <div class="numen" style="padding:24px;background:var(--numen-accent);color:var(--numen-accent-ink);font:var(--numen-font-size)/var(--numen-line-height) var(--numen-font-sans)">
        <span style="display:inline-flex;align-items:center;gap:8px">
          <span>Reading the shed</span>
          <Spinner />
        </span>
      </div>
    `,
  }),
}
