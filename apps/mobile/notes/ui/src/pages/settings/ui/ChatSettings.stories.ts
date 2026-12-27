/** The saved chats in the settings of the phone: how long they are kept, and the deletion of those of a vault. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { SETTINGS_STORY, type SettingsKnobs } from '@/testing/settings/settingsStory'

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

/** The question before the chats of the open vault are deleted. */
export const AsksBeforeDeletion: Story = {
  play: async ({ canvasElement }) => {
    const body = getBody(canvasElement)
    await userEvent.click(await body.findByRole('button', { name: /Delete data/ }))
    await waitFor(() => expect(body.getByText('Delete 12 chats from Garden?')).toBeVisible())
  },
}
