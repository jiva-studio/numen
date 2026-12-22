/** The subscription over a phone kept in memory: the current one and what can be done with it; no plan to choose. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from './phone'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Phone/Settings/Subscription', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

/** A subscription: its plan, the date it renews, the space used, and what can be done with it. */
export const Subscription: Story = { args: { start: ['subscription'] } }

/** No subscription: what Numen Sync gives. */
export const SubscriptionNone: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription'] },
}

/** Cancel subscription asks first, in the alarm colour. */
export const SubscriptionCancel: Story = {
  args: { start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Cancel subscription/ }))
    const keep = await within(document.body).findByRole('button', { name: 'Keep subscription' })
    await waitFor(() => expect(keep).toBeVisible())
  },
}

/** Cancelled: it stays active until its date and does not renew. */
export const SubscriptionCancelled: Story = {
  args: { setup: { subscription: createSubscription('active', true) }, start: ['subscription'] },
}

/** A failed payment heads the page, with the row that updates the payment method. */
export const SubscriptionPaymentFailed: Story = {
  args: { setup: { subscription: createSubscription('grace') }, start: ['subscription'] },
}

/** Expired: the vaults in the cloud can only be read. */
export const SubscriptionExpired: Story = {
  args: { setup: { subscription: createSubscription('readOnly') }, start: ['subscription'] },
}
