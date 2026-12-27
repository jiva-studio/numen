/** The Keep chats row of the settings of Chat History, over an invented device. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { createRetentionClient, type RetentionSetup } from '../testing/retentionClient'
import RetentionPanel from './RetentionPanel.vue'

const meta: Meta<RetentionSetup> = {
  title: 'Plugins/Chat History/Retention',
  parameters: { layout: 'fullscreen' },
  render: (setup) => ({
    components: { RetentionPanel },
    setup: () => ({ client: createRetentionClient(setup) }),
    template: `
      <div class="numen bg-surface" style="min-block-size: 100vh; padding: 1.5rem">
        <div style="max-inline-size: 45rem; margin: auto; --settings-control: 16.25rem">
          <RetentionPanel :client="client" />
        </div>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<RetentionSetup>

async function choose(canvasElement: HTMLElement, period: string): Promise<void> {
  const body = within(canvasElement.ownerDocument.body)
  await userEvent.click(await body.findByRole('button', { name: 'Keep chats', expanded: false }))
  await userEvent.click(await body.findByRole('menuitemradio', { name: period }))
}

/** Chats are kept forever until a person chooses a period. */
export const Settings: Story = {}

/** A period that deletes chats asks first and is saved by Apply. */
export const AppliesAPeriod: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await choose(canvasElement, '6 months')
    const dialog = await body.findByRole('alertdialog')
    await expect(dialog).toHaveTextContent(
      '3 chats will be deleted across all vaults on this device.',
    )
    await userEvent.click(within(dialog).getByRole('button', { name: 'Apply' }))
    await expect(await body.findByText('6 months')).toBeVisible()
  },
}

/** The setting could not be read. */
export const NotLoaded: Story = {
  args: { loadFailure: 'the chat archive could not be read or saved' },
}
