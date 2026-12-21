/**
 * The phone as the Play listing shows it, over the same core in memory as the other stories of the home screen: a
 * message spoken into the agent button over an open note, the vaults over the chats with nothing to warn about, and the QR code
 * that links a new device to the identity.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { HEARD, getButton, openView } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Phone/Home screen/Listing', ...PHONE_STORY }

export default meta
type Story = StoryObj

/** The launch checklist opened, then a hold on the agent button records, and the words land in the message as heard. */
export const ADictation: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(canvas.getAllByRole('button', { name: /^Launch checklist/ })[0])
    await waitFor(() =>
      expect(canvas.getByRole('heading', { name: 'Launch checklist', level: 1 })).toBeVisible(),
    )
    const agent = getButton(canvasElement, 'Ask Numen; hold to talk')
    await userEvent.pointer({ keys: '[MouseLeft>]', target: agent })
    const field = canvas.getByRole('textbox', { name: 'Message to Numen' })
    await waitFor(() => expect(field).toHaveValue(HEARD), { timeout: 10_000 })
  },
}

/** The vaults on the phone and in Numen Sync over the chats, with nothing to warn about. */
export const TheVaultsInSync: Story = {
  parameters: { trouble: { health: [] } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await openView(canvasElement, 'Chats')
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    for (const name of ['Notebook', 'Family', 'Archive']) {
      await waitFor(() => expect(within(sheet).getByText(name)).toBeVisible())
    }
  },
}

/** Settings from the vaults, then Account; Link a new device shows the QR code of the phone. */
export const ALinkCode: Story = {
  parameters: { trouble: { health: [] } },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await userEvent.click(within(sheet).getByTestId('open-settings'))
    await userEvent.click(await canvas.findByTestId('settings-account'))
    await userEvent.click(await canvas.findByRole('button', { name: /Link a new device/ }))
    const link = await canvas.findByTestId('device-link')
    await waitFor(() =>
      expect(within(link).getByText(/choose Use existing and scan this code/)).toBeVisible(),
    )
  },
}
