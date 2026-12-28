/** What does not work, above the list of vaults: at most the two worst problems, each a row; the settings show all. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { SYNC_FAILURE, getButton } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Vaults/Problems', ...PHONE_STORY }

export default meta
type Story = StoryObj

async function openProblems(canvasElement: HTMLElement, titles: readonly RegExp[]): Promise<void> {
  await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
  const sheet = await within(canvasElement.ownerDocument.body).findByRole('dialog', { name: 'Vaults' })
  await waitFor(async () => {
    const rows = within(sheet).getAllByTestId('problem')
    await expect(rows).toHaveLength(titles.length)
    for (const [index, title] of titles.entries()) await expect(rows[index]).toHaveTextContent(title)
    await expect(rows[0]).toBeVisible()
  })
}

/** Sync stopped: one row names the cause, and what follows from it is not told again. */
export const TheVaultsWhenSyncStops: Story = {
  parameters: { trouble: SYNC_FAILURE },
  play: async ({ canvasElement }) => {
    await openProblems(canvasElement, [/^Could not sign in$/])
  },
}

/** An ended subscription: what follows from it and the day the cloud deletes the vaults; a tap opens its page. */
export const TheVaultsWithEndedSubscription: Story = {
  parameters: { trouble: { health: [], subscription: 'readOnly' } },
  play: async ({ canvasElement }) => {
    await openProblems(canvasElement, [/^Subscription ended.*12\/04\/2027/])
  },
}

/** A synced vault and an identity without a backup: a row above the vaults opens the Account page. */
export const TheVaultsWithoutBackup: Story = {
  parameters: { trouble: { health: [], hasNoBackup: true, isVaultSynced: true } },
  play: async ({ canvasElement }) => {
    await openProblems(canvasElement, [/^Back up your identity/])
  },
}

/** An ended subscription and an identity without a backup: two rows, the worst first. */
export const TheVaultsWithTwoProblems: Story = {
  parameters: { trouble: { health: [], hasNoBackup: true, subscription: 'readOnly' } },
  play: async ({ canvasElement }) => {
    await openProblems(canvasElement, [/^Subscription ended/, /^Back up your identity/])
  },
}
