/** An action of the settings that did not work, told in the toast of the phone over the page it was made on. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'
import { PluginRefusal } from '@/shared/testing/pluginFetch'

const meta: Meta = { title: 'Screens/Phone/Settings/Failures', ...PHONE_STORY }

export default meta
type Story = StoryObj

const getBody = (canvasElement: HTMLElement) => within(canvasElement.ownerDocument.body)

async function openSection(canvasElement: HTMLElement, section: string): Promise<void> {
  const body = getBody(canvasElement)
  await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
  await userEvent.click(await body.findByTestId('open-settings'))
  await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
  await userEvent.click(await body.findByTestId(`settings-${section}`))
}

async function act(
  canvasElement: HTMLElement,
  row: RegExp,
  action: string | RegExp,
): Promise<void> {
  const body = getBody(canvasElement)
  await userEvent.click(await body.findByRole('button', { name: row }))
  const sheet = await body.findByRole('dialog')
  await userEvent.click(await within(sheet).findByRole('button', { name: action }))
  await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
}

async function expectToast(
  canvasElement: HTMLElement,
  title: string,
  reason: string,
): Promise<void> {
  const toast = getBody(canvasElement).getByRole('alert')
  await waitFor(() => expect(within(toast).getByText(title)).toBeVisible())
  await expect(within(toast).getByText(reason)).toBeVisible()
}

/** A period that was not saved because the chats of a vault could not be counted; the row shows the period in force. */
export const ChatPeriodNotSaved: Story = {
  parameters: {
    trouble: { health: [] },
    settings: {
      answers: { PreviewRetention: new PluginRefusal('not_found', 'chat or message not found', 404) },
    },
  },
  play: async ({ canvasElement }) => {
    await openSection(canvasElement, 'chat-history')
    await act(canvasElement, /^Keep chats/, /^1 month/)
    await expectToast(canvasElement, 'Setting not saved', 'Make sure all vaults are available')
  },
}
