/**
 * A phone whose one vault holds nothing yet: what Plex and the notes say then, and the first note made from Plex. Both say
 * of a synced vault whether its notes are downloading, or why they are not.
 * Create note asks for the title in the search, as every note made on the phone is named.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { EMPTY_VAULTS, openView } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Screens/Phone/Vaults/Empty vault',
  ...PHONE_STORY,
  parameters: { onPhone: EMPTY_VAULTS },
}

export default meta
type Story = StoryObj

const FAILED_DOWNLOAD = {
  state: 'connected',
  phase: 'waiting',
  failure: "Can't connect right now. Check your internet connection and try again.",
} as const

const typeTitle = async (canvas: HTMLElement, title: string) => {
  const field = within(canvas).getByRole('searchbox')
  await waitFor(() => expect(field).toHaveFocus())
  await userEvent.type(field, title)
}

/** A vault with no notes yet: Plex says so and offers to make the first note. */
export const AnEmptyVault: Story = {
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await waitFor(() => expect(plex.getByText('No notes in this vault')).toBeVisible())
    await expect(plex.getByRole('button', { name: 'Create note' })).toBeVisible()
  },
}

/** Plex of a synced vault whose first download runs. */
export const ThePlexOfADownloadingVault: Story = {
  parameters: { trouble: { syncedVault: { state: 'connected', phase: 'syncing' } } },
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await expect(await plex.findByText('Downloading notes…')).toBeVisible()
    await expect(plex.queryByRole('button', { name: 'Create note' })).toBeNull()
  },
}

/** Plex of a synced vault whose first download failed, with the reason. */
export const ThePlexOfAVaultNotDownloaded: Story = {
  parameters: { trouble: { syncedVault: FAILED_DOWNLOAD } },
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await expect(await plex.findByText('Vault not downloaded')).toBeVisible()
    await expect(plex.getByText(FAILED_DOWNLOAD.failure)).toBeVisible()
  },
}

/** The notes of a vault with none say so in the same way. */
export const TheNotesOfAnEmptyVault: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const empty = await within(canvasElement).findByTestId('notes-empty')
    await expect(empty).toHaveTextContent('No notes in this vault')
    await expect(within(empty).getByRole('button', { name: 'Create note' })).toBeVisible()
  },
}

/** A synced vault whose first download runs. */
export const TheNotesOfADownloadingVault: Story = {
  parameters: { trouble: { syncedVault: { state: 'connected', phase: 'syncing' } } },
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const notes = within(within(canvasElement).getByRole('region', { name: 'Notes' }))
    await expect(await notes.findByText('Downloading notes…')).toBeVisible()
    await expect(notes.queryByText('No notes in this vault')).toBeNull()
  },
}

/** A synced vault whose first download failed, with the reason. */
export const TheNotesOfAVaultNotDownloaded: Story = {
  parameters: { trouble: { syncedVault: FAILED_DOWNLOAD } },
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const notes = within(within(canvasElement).getByRole('region', { name: 'Notes' }))
    const failure = await notes.findByTestId('notes-not-downloaded')
    await expect(failure).toHaveTextContent('Vault not downloaded')
    await expect(failure).toHaveTextContent('Check your internet connection')
  },
}

/** Create note on the empty Plex asks for the title in the search; the note made is drawn in the middle. */
export const TheFirstNoteOnThePlex: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await userEvent.click(await plex.findByRole('button', { name: 'Create note' }))
    await typeTitle(canvasElement, 'First steps')
    const results = await within(canvasElement).findByRole('region', { name: 'Results' })
    await userEvent.click(within(results).getByTestId('create-note'))
    await waitFor(() => expect(plex.getAllByText('First steps').length).toBeGreaterThan(0))
    await expect(plex.queryByText('No notes in this vault')).toBeNull()
  },
}
