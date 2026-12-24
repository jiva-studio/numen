/**
 * The whole phone as one screen: Plex, the notes and the chats of a made-up notebook vault side by side, a note or a
 * chat opened over them, and the floating bar. The notes, files and vaults come from a core held in memory through the
 * real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it. Everything
 * can be used: the capsule and a swipe switch the views, a row opens its note, the agent button opens the message
 * field, a tap on the microphone in it dictates, and the avatar opens the vaults.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import {
  COMPUTE_LIMIT,
  SYNC_FAILURE,
  focusInPlex,
  getButton,
  openNote,
  openView,
} from '@/testing/home'
import { PHONE_STORY, type PhoneKnobs } from '@/testing/home/phoneStory'

const meta: Meta<PhoneKnobs> = { title: 'Phone/Home screen', ...PHONE_STORY }

export default meta
type Story = StoryObj<PhoneKnobs>

/**
 * Plex around the notebook: the real plugin draws the note the vault opens with and its children, and the real Taxonomy
 * plugin the tags of each under its node.
 */
export const APhone: Story = {
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    for (const text of ['Home', 'Work', '2027 goals', 'Lisbon in April', 'goals', 'travel']) {
      await waitFor(() => expect(plex.getAllByText(text).length).toBeGreaterThan(0))
    }
  },
}

/** Plex walked down to Atlas: its parents above, its children below, and the tags of each note under its node. */
export const ANoteInPlex: Story = {
  play: async ({ canvasElement }) => {
    const plex = await focusInPlex(canvasElement, ['Work', 'Atlas'])
    for (const label of [
      '2027 goals, parent',
      'Field team, parent',
      'Offline sync design, child',
    ]) {
      await expect(await plex.findByLabelText(label)).toBeVisible()
    }
    for (const text of ['project', 'mobile', 'goals', 'planning', 'design', 'sync', 'meeting']) {
      await waitFor(() => expect(plex.getAllByText(text).length).toBeGreaterThan(0))
    }
  },
}

/** The notes: the capsule moves its marker to Notes and the screens slide. */
export const TheNotes: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const list = await within(canvasElement).findByTestId('note-list')
    await waitFor(() => expect(within(list).getByText('Atlas decisions')).toBeVisible())
  },
}

/** A row opens its note over the views, with Back and Edit in the bar. */
export const ANote: Story = {
  play: async ({ canvasElement }) => {
    await openNote(canvasElement)
  },
}

/** A row opens its note over the views, with Back and Edit in the bar; Edit shows the Markdown, Back returns. */
export const OpensANote: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openNote(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Edit'))
    const markdown = canvas.getByRole('textbox', { name: 'Markdown of the note' })
    await expect((markdown as HTMLTextAreaElement).value).toContain(
      'discoverability and understanding',
    )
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
    await userEvent.click(canvas.getByRole('button', { name: /What we decided about sync/ }))
    const page = within(await canvas.findByRole('region', { name: 'Page' }))
    await expect(
      await page.findByText(
        (_, element) =>
          element?.tagName === 'P' &&
          /newest edit of a field wins/u.test(element.textContent ?? ''),
      ),
    ).toBeVisible()
    await expect(
      canvas.getByRole('textbox', { name: 'Message to Numen' }).closest('[inert]'),
    ).toBeNull()
  },
}

/** A search of the notes for a topic: every note that mentions it, each with its line. */
export const ASearch: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Notebook'))
    await userEvent.type(canvas.getByRole('searchbox'), 'offline')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() =>
      expect(
        within(list)
          .getAllByTestId('file-row')
          .map((row) => row.dataset['path']),
      ).toStrictEqual([
        'Work.md',
        'Projects/Atlas.md',
        'Projects/Offline sync design.md',
        'Projects/Launch checklist.md',
        'Projects/Hiring.md',
        'Meetings/Atlas weekly 12 Jan.md',
        'Journal/2027-01-14.md',
        'Reading/The Design of Everyday Things.md',
      ]),
    )
  },
}

/** The avatar opens the vaults, headed by the reached monthly limit; choosing Family draws Family. */
export const TheVaults: Story = {
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(COMPUTE_LIMIT.text)).toBeVisible())
    await userEvent.click(within(sheet).getByRole('button', { name: /^Family/ }))
    await waitFor(() => expect(getButton(canvasElement, 'Family, switch vault')).toBeVisible())
  },
}

/** The used allowance in a square after the actions; a tap opens the subscription, and Back there the views. */
export const TheVaultsWithUsage: Story = {
  args: { usedPercent: 50 },
  parameters: { trouble: { health: [] } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await userEvent.click(
      await within(sheet).findByRole('button', {
        name: 'Subscription, 50% used, resets 12 January',
      }),
    )
    const canvas = within(canvasElement)
    await waitFor(() => expect(canvas.getByRole('heading', { name: 'Subscription' })).toBeVisible())
    await userEvent.click(getButton(canvasElement, 'Back'))
    await waitFor(() =>
      expect(canvas.getByRole('region', { name: 'Views' })).not.toHaveAttribute('inert'),
    )
  },
}

/** Sync stopped: one row on a tinted ground names what does not work, above the vaults. */
export const TheVaultsWhenSyncStops: Story = {
  parameters: { trouble: SYNC_FAILURE },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    const status = await within(sheet).findByTestId('plugin-health')
    await expect(status).toHaveTextContent('Could not sign in')
    await expect(status).toHaveTextContent('Could not sync the vault «Notebook»')
    await expect(within(sheet).queryByText(/look at the log/)).toBeNull()
  },
}

/** An identity without a backup: a row above the vaults opens the Account page. */
export const TheVaultsWithoutBackup: Story = {
  parameters: { trouble: { health: [], hasNoBackup: true } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() =>
      expect(within(sheet).getByRole('button', { name: /^Back up your identity/ })).toBeVisible(),
    )
  },
}

/** An identity without a backup and a plugin that does not work: both rows above the vaults. */
export const TheVaultsWithoutBackupAtTheLimit: Story = {
  parameters: { trouble: { hasNoBackup: true } },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(COMPUTE_LIMIT.text)).toBeVisible())
    await expect(
      await within(sheet).findByRole('button', { name: /^Back up your identity/ }),
    ).toBeVisible()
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
    await userEvent.click(getButton(canvasElement, 'Search Notebook'))
    await userEvent.type(canvas.getByRole('searchbox'), 'Blueberries')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() => expect(within(list).queryAllByTestId('file-row')).toHaveLength(0))
    await expect(within(list).getByTestId('create-note')).toHaveTextContent('Blueberries')
  },
}
