/** Copy and the ratings under a reply of the agent on the phone, and the sheet that sends one. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { asFailure } from '@numen/result'
import { openView } from '@/testing/home'
import { createChatsArchive } from '@/testing/home/fixtures/chatsArchive'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Chats/Feedback', ...PHONE_STORY }

export default meta
type Story = StoryObj

const openDinner = async (canvas: HTMLElement) => {
  await openView(canvas, 'Chats')
  await userEvent.click(await within(canvas).findByText('A quick vegetarian dinner'))
  await within(canvas).findAllByRole('button', { name: 'Copy' })
}

const openSheet = async (canvas: HTMLElement, icon: 'Good reply' | 'Report') => {
  await openDinner(canvas)
  await userEvent.click(within(canvas).getAllByRole('button', { name: icon }).at(-1)!)
  const name = icon === 'Report' ? 'Report' : 'Send feedback'
  return within(await within(canvas.ownerDocument.body).findByRole('dialog', { name }))
}

/** A finished reply ends with Copy and the two ratings. */
export const Icons: Story = {
  play: async ({ canvasElement }) => {
    await openDinner(canvasElement)
    await expect(within(canvasElement).getByRole('button', { name: 'Report' })).toBeVisible()
  },
}

/** A good reply: what will be sent, with no comment and no conversation yet. */
export const GoodReply: Story = {
  play: async ({ canvasElement }) => {
    const sheet = await openSheet(canvasElement, 'Good reply')
    await expect(sheet.getByRole('checkbox')).not.toBeChecked()
  },
}

/** A bad reply is a report, here with a comment and the whole conversation. */
export const Report: Story = {
  play: async ({ canvasElement }) => {
    const sheet = await openSheet(canvasElement, 'Report')
    await userEvent.type(sheet.getByRole('textbox'), 'The dal takes an hour, not half of one')
    await userEvent.click(sheet.getByRole('checkbox'))
    await expect(sheet.getByRole('checkbox')).toBeChecked()
  },
}

/** A rating that was sent is marked. */
export const Sent: Story = {
  play: async ({ canvasElement }) => {
    const sheet = await openSheet(canvasElement, 'Good reply')
    await userEvent.click(sheet.getByRole('button', { name: 'Send' }))
    await expect(
      await within(canvasElement).findByRole('button', { name: 'Good reply', pressed: true }),
    ).toBeVisible()
  },
}

/** A send that failed keeps the sheet with the comment and the reason. */
export const SendFailed: Story = {
  parameters: {
    createAgent: () => ({
      feedback: {
        device: { platform: 'android', appVersion: '1.4.0' },
        send: () =>
          Promise.resolve(
            asFailure("Can't connect right now. Check your internet connection and try again."),
          ),
      },
    }),
  },
  play: async ({ canvasElement }) => {
    const sheet = await openSheet(canvasElement, 'Report')
    await userEvent.type(sheet.getByRole('textbox'), 'The dal takes an hour')
    await userEvent.click(sheet.getByRole('button', { name: 'Send' }))
    await expect(await sheet.findByText(/Can't connect right now/u)).toBeVisible()
    await expect(sheet.getByRole('textbox')).toHaveValue('The dal takes an hour')
  },
}

/** A conversation over the size that is sent: the sheet says that its oldest messages are left out. */
export const LongConversation: Story = {
  parameters: {
    createAgent: () => ({
      createChatHistory: () =>
        createChatsArchive([
          {
            id: 'long',
            title: 'A quick vegetarian dinner',
            when: 'Last week',
            turns: Array.from({ length: 12 }, (_, at) => [
              { isMine: true, text: `What goes with the dal on day ${at + 1}?` },
              { isMine: false, text: `Day ${at + 1}: ${'rice, flatbread and pickled onions. '.repeat(700)}` },
            ]).flat(),
          },
        ]),
    }),
  },
  play: async ({ canvasElement }) => {
    const sheet = await openSheet(canvasElement, 'Report')
    await userEvent.click(sheet.getByRole('checkbox'))
    await expect(await sheet.findByText(/the oldest messages will not be sent/u)).toBeVisible()
  },
}
