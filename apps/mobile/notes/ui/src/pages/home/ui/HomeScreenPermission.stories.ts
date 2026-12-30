/** The question for the permission to send data to AI companies: before the first message, and with the services off. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openView } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Home/AI permission', ...PHONE_STORY }

export default meta
type Story = StoryObj

async function expectCard(canvasElement: HTMLElement): Promise<void> {
  const card = await within(canvasElement).findByRole('region', { name: 'Allow the AI agent?' })
  await waitFor(() => expect(card).toBeVisible())
}

/** The first message waits in the field while the card asks. */
export const TheFirstMessage: Story = {
  parameters: { trouble: { aiPermission: 'undecided' } },
  play: async ({ canvasElement }) => {
    await userEvent.click(getButton(canvasElement, 'Ask Numen'))
    const field = within(canvasElement).getByRole('textbox', { name: 'Message to Numen' })
    await userEvent.type(field, 'Move the review to Friday', { delay: null })
    await userEvent.click(getButton(canvasElement, 'Send to Numen'))
    await expectCard(canvasElement)
    await expect(field).toHaveValue('Move the review to Friday')
    await expect(field).not.toHaveFocus()
  },
}

/** The agent button is grey. */
export const ServicesOff: Story = {
  parameters: { trouble: { aiPermission: 'off' } },
  play: async ({ canvasElement }) => {
    await expect(getButton(canvasElement, 'Ask Numen, AI services are off')).toBeVisible()
  },
}

/** A tap on the grey button asks again. */
export const ServicesOffAndTapped: Story = {
  parameters: { trouble: { aiPermission: 'off' } },
  play: async ({ canvasElement }) => {
    await userEvent.click(getButton(canvasElement, 'Ask Numen, AI services are off'))
    await expectCard(canvasElement)
  },
}

/** An old chat can be read. */
export const AnOldChatWithServicesOff: Story = {
  parameters: { trouble: { aiPermission: 'off' } },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
    await waitFor(() => expect(getButton(canvasElement, 'Back')).toBeVisible())
    await expect(getButton(canvasElement, 'Start dictation, AI services are off')).toBeVisible()
  },
}
