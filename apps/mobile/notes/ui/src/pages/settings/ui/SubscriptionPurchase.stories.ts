/**
 * Buying the subscription in Google Play over a phone kept in memory: the plans it sells, why it cannot sell one, the
 * thanks for a bought one, and restoring a purchase.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from '@/testing/settings/phone'
import { createPlaySubscription } from '@/testing/settings/playSubscription'
import { MIXED_OFFERS } from '@/testing/settings/playStore'
import { PAID_BEFORE } from '@/testing/settings/purchasePhone'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from '@/testing/settings/settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Screens/Phone/Subscription/Purchase', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

const subscription = createSubscription('none')

/** The plans at the prices of Google Play, a month in euros and a year in francs: no saving is said. */
export const PurchaseOtherCurrency: Story = {
  args: { setup: { subscription, play: { offers: MIXED_OFFERS } }, start: ['subscription'] },
}

/** A phone that cannot buy in Google Play: the page shows no plans and no card about it. */
export const PurchaseUnavailable: Story = {
  args: { setup: { subscription, play: { failure: 'billingUnavailable' } }, start: ['subscription'] },
}

/** The thanks for a bought plan; Done leads to the page of the subscription. */
export const PurchaseThanks: Story = {
  args: {
    setup: { subscription: { ...createPlaySubscription('active'), plan: 'plus-month' } },
    start: ['subscription', 'thanks'],
  },
}

/** The Google account pays for nothing: a sheet says so after a tap on the row that restores a purchase. */
export const RestoreNotFound: Story = {
  tags: ['behavior'],
  args: { setup: { subscription }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /^Restore purchases/ }))
    const title = await within(document.body).findByText('No subscription found')
    await waitFor(() => expect(title).toBeVisible())
    await userEvent.click(within(document.body).getByRole('button', { name: 'OK' }))
    await waitFor(() => expect(within(document.body).queryByText('No subscription found')).toBeNull())
    await expect(canvas.getAllByTestId('plan')).toHaveLength(4)
  },
}

/** The Google account pays for another identity: the row that restores a purchase offers the move, and there are no plans. */
export const RestoreFromOtherIdentity: Story = {
  args: {
    setup: {
      subscription,
      play: { purchases: [PAID_BEFORE] },
    },
    start: ['subscription'],
  },
}
