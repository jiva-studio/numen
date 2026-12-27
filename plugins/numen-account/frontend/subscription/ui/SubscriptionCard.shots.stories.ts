/** The pictures of a license key in the manual. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { createArgs, createResponse } from '../testing/subscriptionCard'
import SubscriptionCard from './SubscriptionCard.vue'
import '../../ui/settings.css'

const HAVE_KEY = 'I have a key'
const PLUS_LINE = 'Plus, $12 / month, billed monthly'
const KEY = 'ABCDE-FGHIJ-KLMNO-PQRST-UVWXY'

const meta = {
  title: 'Screenshots/Desktop/Manual/License key',
  component: SubscriptionCard,
  args: createArgs(() => Promise.resolve(createResponse({}))),
} satisfies Meta<typeof SubscriptionCard>

export default meta
type Story = StoryObj<typeof meta>

const openKeyDialog = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await userEvent.click(await canvas.findByRole('button', { name: HAVE_KEY }))
  return within(
    await within(canvasElement.ownerDocument.body).findByRole('dialog', { name: HAVE_KEY }),
  )
}

/** The dialog before a key is typed. */
export const KeyEmpty: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key', app: 'docs', width: 640, height: 334 }],
  },
  play: async ({ canvasElement }) => {
    const dialog = await openKeyDialog(canvasElement)
    await expect(dialog.getByLabelText('License key')).toHaveValue('')
    await expect(dialog.getByRole('button', { name: 'Link key' })).toBeDisabled()
  },
}

/** The key belongs to another identity: the refusal stays in the dialog with the key. */
export const KeyRefused: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key-refused', app: 'docs', width: 640, height: 358 }],
  },
  args: createArgs(
    () => Promise.resolve(createResponse({})),
    () => Promise.resolve({ subscription: createResponse({}), refusal: 'keyUsed' as const }),
  ),
  play: async ({ canvasElement }) => {
    const dialog = await openKeyDialog(canvasElement)
    await userEvent.type(dialog.getByLabelText('License key'), KEY)
    await userEvent.click(dialog.getByRole('button', { name: 'Link key' }))
    await expect(await dialog.findByRole('alert')).toHaveTextContent(
      'This key is already used by another identity.',
    )
    await expect(dialog.getByLabelText('License key')).toHaveValue(KEY)
  },
}

/** The key is linked: the dialog closes and the card shows the plan. */
export const KeyLinked: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key-linked', app: 'docs', width: 640, height: 236, drawn: 10_000 }],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const dialog = await openKeyDialog(canvasElement)
    await userEvent.type(dialog.getByLabelText('License key'), KEY.toLowerCase())
    await userEvent.click(dialog.getByRole('button', { name: 'Link key' }))
    await expect(await canvas.findByText(PLUS_LINE)).toBeVisible()
    await expect(
      within(canvasElement.ownerDocument.body).queryByRole('dialog', { name: HAVE_KEY }),
    ).toBeNull()
    await expect(canvas.queryByRole('button', { name: HAVE_KEY })).toBeNull()
  },
}
