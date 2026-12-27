/** The saved chats in the settings of the phone: how long they are kept, and the deletion of those of a vault. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = {
  title: 'Screens/Phone/Settings/Chats',
  ...SETTINGS_STORY,
  args: { setup: {}, start: ['chat-history'] },
}

export default meta
type Story = StoryObj<SettingsKnobs>

const getBody = (canvasElement: HTMLElement) => within(canvasElement.ownerDocument.body)

/** Indexing, the list for agents, how long chats are kept and the deletion of the chats of the vault. */
export const ChatHistory: Story = {}

/** A period that deletes chats asks first and is saved by Apply. */
export const AppliesAPeriod: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const body = getBody(canvasElement)
    await userEvent.click(await body.findByRole('button', { name: /Keep chats/ }))
    await userEvent.click(await body.findByRole('button', { name: /6 months/ }))
    await waitFor(() =>
      expect(
        body.getByText('3 chats will be deleted across all vaults on this device.'),
      ).toBeVisible(),
    )
    await userEvent.click(body.getByRole('button', { name: 'Apply' }))
    await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
    await expect(await body.findByRole('button', { name: /Keep chats.*6 months/ })).toBeVisible()
  },
}

/** The question before the chats of the open vault are deleted. */
export const AsksBeforeDeletion: Story = {
  play: async ({ canvasElement }) => {
    const body = getBody(canvasElement)
    await userEvent.click(await body.findByRole('button', { name: /Delete data/ }))
    await waitFor(() => expect(body.getByText('Delete 12 chats from Garden?')).toBeVisible())
  },
}
