/**
 * The search relevance section of the settings, over an invented relevance service. Also the test
 * corpus: each story is run in a browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { createClient, STATE } from '../fixtures/client'
import { WORDS } from '../lib/words'
import FloorPanel from './FloorPanel.vue'

const meta = {
  title: 'Plugins/Search Relevance/Panel',
  component: FloorPanel,
  parameters: { layout: 'fullscreen' },
  args: { pluginId: 'md.numen.tools.search.relevance', values: {}, client: createClient(STATE) },
  render: (args) => ({
    components: { FloorPanel },
    setup: () => ({ args }),
    template: `
      <div class="numen bg-surface" style="min-block-size:100vh;padding:1.5rem">
        <div style="max-inline-size:36rem"><FloorPanel v-bind="args" /></div>
      </div>
    `,
  }),
} satisfies Meta<typeof FloorPanel>

export default meta
type Story = StoryObj<typeof meta>

/** The threshold calibrated on the vault, and a query checked against it. */
export const ChecksAQuery: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(WORDS.sourceCalibrated)).toBeVisible()
    await userEvent.type(canvas.getByRole('textbox', { name: WORDS.probeLabel }), 'raised beds')
    await userEvent.click(canvas.getByRole('button', { name: WORDS.probeButton }))
    await expect(await canvas.findByRole('status')).toHaveTextContent('Best match 0.46')
  },
}

/** Manual shows the slider for a threshold of one's own. */
export const SetByHand: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('radio', { name: WORDS.modeManual }))
    await expect(await canvas.findByText(WORDS.sliderHint)).toBeVisible()
  },
}
