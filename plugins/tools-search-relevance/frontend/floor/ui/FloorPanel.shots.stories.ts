/** The picture of the search relevance section in the settings of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { Settings } from '@lucide/vue'
import { createClient, STATE } from '../fixtures/client'
import { t } from '../../lib/t'
import FloorPanel from './FloorPanel.vue'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Search Relevance',
  component: FloorPanel,
  parameters: { layout: 'fullscreen' },
  args: { pluginId: 'md.numen.tools.search.relevance', values: {}, client: createClient(STATE) },
} satisfies Meta<typeof FloorPanel>

export default meta
type Story = StoryObj<typeof meta>

/** The section in the settings tab of the window, a query checked against the threshold. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'tab', tab: { title: 'Settings', icon: Settings } },
    screenshot: [{ name: 'relevance' }],
  },
  args: { client: createClient({ ...STATE, model: 'bge-m3' }) },
  render: (args) => ({
    components: { FloorPanel },
    setup: () => ({ args }),
    template: `
      <div class="numen bg-surface" style="padding:1.5rem 2rem">
        <div style="max-inline-size:36rem"><FloorPanel v-bind="args" /></div>
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(t('source.calibrated'))).toBeVisible()
    await userEvent.type(canvas.getByRole('textbox', { name: t('probe.label') }), 'erasing a bit')
    await userEvent.click(canvas.getByRole('button', { name: t('probe.check') }))
    await expect(await canvas.findByRole('status')).toHaveTextContent('Best match 0.46')
  },
}
