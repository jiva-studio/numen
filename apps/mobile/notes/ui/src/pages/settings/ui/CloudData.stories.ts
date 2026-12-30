/** The deletion of the cloud data on the Account page, over a phone kept in memory. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from '@/testing/settings/phone'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from '@/testing/settings/settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Screens/Phone/Settings/Cloud data', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

/** Delete cloud data asks first, in the alarm colour, what the deletion removes and what stays. */
export const Asks: Story = {
  args: { start: ['account'] },
  play: async ({ canvasElement }) => {
    await userEvent.click(
      await getCanvas(canvasElement).findByRole('button', { name: /Delete cloud data/ }),
    )
    const remove = await within(document.body).findByRole('button', { name: 'Delete' })
    await waitFor(() => expect(remove).toBeVisible())
  },
}

const PAID_IN_APP_STORE = { ...createSubscription('active'), role: 'owner', store: 'appStore' }

/** On a phone of the App Store the question about a subscription bought there offers its management too. */
export const AsksWithAppStoreSubscription: Story = {
  args: {
    setup: {
      storeName: 'appStore',
      subscription: PAID_IN_APP_STORE,
    },
    start: ['account'],
  },
  play: async (context) => {
    await Asks.play?.(context)
    const manage = within(document.body).getByRole('button', { name: 'Manage in the store' })
    await userEvent.click(manage)
    await expect(manage).toBeVisible()
  },
}

/** Once the cloud data is deleted, the page says so and offers its deletion no more. */
export const Deleted: Story = {
  args: { start: ['account'] },
  play: async (context) => {
    await Asks.play?.(context)
    await userEvent.click(within(document.body).getByRole('button', { name: 'Delete' }))
    await expect(
      await getCanvas(context.canvasElement).findByText(
        'The cloud data of this identity is deleted. Syncing is stopped.',
      ),
    ).toBeVisible()
  },
}
