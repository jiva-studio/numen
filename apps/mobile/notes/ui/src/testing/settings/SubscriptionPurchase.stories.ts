/**
 * Buying the subscription in Google Play over a phone kept in memory: the plans it sells and why it cannot sell one, and
 * restoring a purchase.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from './phone'
import { MIXED_OFFERS } from './playStore'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Phone/Settings/Subscription purchase', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

const subscription = createSubscription('none')

/** The plans at the prices of Google Play, a month in euros and a year in francs: no saving is said. */
export const PurchaseOtherCurrency: Story = {
  args: { setup: { subscription, play: { offers: MIXED_OFFERS } }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await expect(await canvas.findByText('6,00 € / month')).toBeVisible()
    await userEvent.click(canvas.getByRole('radio', { name: /Yearly/ }))
    await expect(await canvas.findByText('54,00 CHF / year')).toBeVisible()
    await expect(canvas.queryByText(/^Save /)).toBeNull()
  },
}

/** Google Play sells nothing on this phone: the reason replaces the plans. */
export const PurchaseUnavailable: Story = {
  args: { setup: { subscription, play: { isAway: true } }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await expect(await canvas.findByText("Subscriptions can't be bought on this phone right now.")).toBeVisible()
    await expect(canvas.queryByTestId('plan')).toBeNull()
  },
}

/** The Google account pays for nothing: the row that restores a purchase says so under it. */
export const RestoreNotFound: Story = {
  args: { setup: { subscription }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /^Restore purchases/ }))
    await expect(await canvas.findByText('No subscription found for this Google account.')).toBeVisible()
  },
}

/** The Google account pays for another identity: the reason is under the plans. */
export const PurchaseOtherIdentity: Story = {
  args: {
    setup: {
      subscription,
      play: { purchases: [{ purchaseToken: 'invented-paid', isAcknowledged: true, purchasedAt: 0 }] },
    },
    start: ['subscription'],
  },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Plus/ }))
    const subscribe = await within(document.body).findByRole('button', { name: 'Subscribe' })
    await waitFor(() => expect(subscribe).toBeVisible())
    await userEvent.click(subscribe)
    await expect(await canvas.findByText(/^This Google account already pays/)).toBeVisible()
  },
}
