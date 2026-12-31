/**
 * The whole phone as one screen: Plex, the notes and the chats of a made-up notebook vault side by side, a note or a
 * chat opened over them, and the floating bar. The notes, files and vaults come from a core held in memory through the
 * real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it. Everything
 * can be used: the capsule and a swipe switch the views, a row opens its note, the agent button opens the message
 * field, a tap on the microphone in it dictates, and the avatar opens the vaults.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { COMPUTE_LIMIT, getButton, getNoteText, openNote, openView } from '@/testing/home'
import { PHONE_STORY, type PhoneKnobs } from '@/testing/home/phoneStory'

const meta: Meta<PhoneKnobs> = { title: 'Screens/Phone/Home/Home screen', ...PHONE_STORY }

export default meta
type Story = StoryObj<PhoneKnobs>

/**
 * Plex around the notebook: the real plugin draws the note the vault opens with and its children, and the real Taxonomy
 * plugin the tags of each under its node.
 */
export const APhone: Story = {
  args: { usedPercent: 38 },
  parameters: { trouble: { health: [], subscription: 'active' } },
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    for (const text of ['Home', 'Work', '2027 goals', 'Lisbon in April', 'goals', 'travel']) {
      await waitFor(() => expect(plex.getAllByText(text).length).toBeGreaterThan(0))
    }
  },
}

/** A row opens its note over the views, with Back and Edit in the bar; Edit makes its text editable, Back returns. */
export const OpensANote: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openNote(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Edit'))
    const text = getNoteText(canvasElement)
    await expect(text).toHaveAttribute('contenteditable', 'true')
    await expect(text).toHaveTextContent('discoverability and understanding')
    await userEvent.click(getButton(canvasElement, 'Done'))
    await waitFor(() => expect(text).toHaveAttribute('contenteditable', 'false'))
    await userEvent.click(getButton(canvasElement, 'Back'))
    await waitFor(() =>
      expect(canvas.getByRole('region', { name: 'Views' })).not.toHaveAttribute('inert'),
    )
  },
}

/** The avatar opens the vaults, headed by the reached monthly limit; choosing Family draws Family. */
export const TheVaults: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(COMPUTE_LIMIT.text)).toBeVisible())
    await userEvent.click(within(sheet).getByRole('button', { name: /^Family/ }))
    await waitFor(() => expect(getButton(canvasElement, 'Family, switch vault')).toBeVisible())
  },
}

/** The tile of the plan in the alarm colour once the allowance is used up. */
export const TheVaultsWithNoAllowance: Story = {
  args: { usedPercent: 100 },
  parameters: { trouble: { health: [], subscription: 'active' } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(/^100% until 12 January/)).toBeVisible())
  },
}

/** The allowance is text. The gear opens settings and the subscription opens from there. */
export const TheVaultsWithUsage: Story = {
  args: { usedPercent: 50 },
  parameters: { trouble: { health: [], subscription: 'active' } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await userEvent.click(await within(sheet).findByText(/50% used/))
    await expect(sheet).toBeInTheDocument()
    await userEvent.click(within(sheet).getByTestId('open-settings'))
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByTestId('settings-subscription'))
    await waitFor(() => expect(canvas.getByRole('heading', { name: 'Subscription' })).toBeVisible())
    await userEvent.click(getButton(canvas.getByTestId('settings-screen'), 'Back'))
    await waitFor(() => expect(canvas.getByRole('heading', { name: 'Settings' })).toBeVisible())
    await userEvent.click(getButton(canvas.getByTestId('settings-screen'), 'Back'))
    await waitFor(() =>
      expect(canvas.getByRole('region', { name: 'Views' })).not.toHaveAttribute('inert'),
    )
  },
}

/** A search of the notes that finds nothing says so, and offers no new note: the button of the list makes one. */
export const ASearchThatFindsNothing: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Notebook'))
    await userEvent.type(canvas.getByRole('searchbox'), 'Blueberries')
    await expect(await canvas.findByTestId('notes-no-match')).toBeVisible()
    await expect(canvas.queryByTestId('create-note')).toBeNull()
  },
}
