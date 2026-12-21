/**
 * The whole phone as one screen: Plex, the notes and the chats of a made-up garden vault side by side, a note or a
 * chat opened over them, and the floating bar. The notes, files and vaults come from a core held in memory through
 * the real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it.
 * Everything can be used: the capsule and a swipe switch the views, a row opens its note, the agent button opens the
 * message field (hold it to talk), an answer opens its chat, and the avatar opens the vaults.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { COMPUTE_LIMIT, SYNC_FAILURE } from '@/testing/home'
import { PHONE_STORY, getButton, openView } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Phone/Home screen', ...PHONE_STORY }

export default meta
type Story = StoryObj

/** Plex around the garden: the real Plex draws the focus, its children and its jump; the real Taxonomy their tags. */
export const APhone: Story = {
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    for (const text of ['Garden', 'Tomatoes', 'Compost', 'Recipes', 'vegetable', 'kitchen']) {
      await waitFor(() => expect(plex.getAllByText(text).length).toBeGreaterThan(0))
    }
  },
}

/** The notes: the capsule moves its marker to Notes and the screens slide. */
export const TheNotes: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const list = await within(canvasElement).findByTestId('note-list')
    await waitFor(() => expect(within(list).getByText('Tomatoes')).toBeVisible())
  },
}

/** A row opens its note over the views, with Back and Edit in the bar; Edit shows the Markdown, Back returns. */
export const OpensANote: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(canvas.getAllByRole('button', { name: /^Tomatoes/ })[0]!)
    await waitFor(() =>
      expect(canvas.getByRole('heading', { name: 'Tomatoes', level: 1 })).toBeVisible(),
    )
    await userEvent.click(getButton(canvasElement, 'Edit'))
    const markdown = canvas.getByRole('textbox', { name: 'Markdown of the note' })
    await expect((markdown as HTMLTextAreaElement).value).toContain('San Marzano')
    await userEvent.click(getButton(canvasElement, 'Done'))
    await userEvent.click(getButton(canvasElement, 'Back'))
    await waitFor(() =>
      expect(canvas.getByRole('region', { name: 'Views' })).not.toHaveAttribute('inert'),
    )
  },
}

/** A chat opened from the list: its turns, and the message field open from the start. */
export const AChat: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What to plant in March/ }))
    const page = within(await canvas.findByRole('region', { name: 'Page' }))
    await expect(
      await page.findByText(
        (_, element) =>
          element?.tagName === 'P' && /Peas, kale and spinach/u.test(element.textContent ?? ''),
      ),
    ).toBeVisible()
    await expect(
      canvas.getByRole('textbox', { name: 'Message to Numen' }).closest('[inert]'),
    ).toBeNull()
  },
}

/** The model of a chat: Heron at first, Wren once chosen in the sheet. */
export const AModel: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const body = within(canvasElement.ownerDocument.body)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What to plant in March/ }))
    await userEvent.click(await canvas.findByRole('button', { name: 'Model: Heron' }))
    const sheet = await body.findByRole('dialog', { name: 'Model' })
    await userEvent.click(within(sheet).getByRole('button', { name: /^Wren/ }))
    await expect(await canvas.findByRole('button', { name: 'Model: Wren' })).toBeVisible()
  },
}

/** A message sent from the views is answered in a card above the bar, and the card opens the chat. */
export const AnAnswer: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'Add buy tomato seeds',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen; hold to talk'))
    // Plex says in a status of its own how many notes it has no room for.
    const answer = await waitFor(() => {
      const [found] = canvas
        .getAllByRole('status')
        .filter((one) => one.textContent.includes('Added “Buy tomato seeds” to Seeds 2027'))
      if (!found) throw new Error('no answer yet')
      return found
    })
    await userEvent.click(within(answer).getByRole('button', { name: /^Open the chat/ }))
    const page = await canvas.findByRole('region', { name: 'Page' })
    await waitFor(() => expect(within(page).getAllByText('Add buy tomato seeds')).toHaveLength(2))
  },
}

/** A search of the notes: Compost by its title, then Garden, whose text names the compost. */
export const ASearch: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Garden'))
    await userEvent.type(canvas.getByRole('searchbox'), 'compost')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() =>
      expect(
        within(list)
          .getAllByTestId('file-row')
          .map((row) => row.dataset['path']),
      ).toStrictEqual(['Beds/Compost.md', 'Garden.md']),
    )
  },
}

/** The avatar opens the vaults, headed by the reached chat limit of Numen Compute; choosing Work draws Work. */
export const TheVaults: Story = {
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Garden, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(COMPUTE_LIMIT.text)).toBeVisible())
    await userEvent.click(within(sheet).getByRole('button', { name: /^Work/ }))
    await waitFor(() => expect(getButton(canvasElement, 'Work, switch vault')).toBeVisible())
  },
}

/** Sync stopped: one row on a tinted ground names what does not work, above the vaults. */
export const TheVaultsWhenSyncStops: Story = {
  parameters: { trouble: SYNC_FAILURE },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Garden, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    const status = await within(sheet).findByTestId('plugin-health')
    await expect(status).toHaveTextContent('Could not sign in')
    await expect(status).toHaveTextContent('Could not sync the vault «Garden»')
    await expect(within(sheet).queryByText(/look at the log/)).toBeNull()
  },
}

export const Dark: Story = {
  globals: { theme: 'dark' },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.ownerDocument.documentElement.dataset['theme']).toBe('dark')
  },
}

/** A search that finds nothing in the notes offers to make a note of that title. */
export const ASearchThatFindsNothing: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Garden'))
    await userEvent.type(canvas.getByRole('searchbox'), 'Blueberries')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() => expect(within(list).queryAllByTestId('file-row')).toHaveLength(0))
    await expect(within(list).getByTestId('create-note')).toHaveTextContent('Blueberries')
  },
}
