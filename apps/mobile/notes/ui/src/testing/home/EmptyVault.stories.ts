/**
 * A phone whose one vault holds nothing yet: what Plex and the notes say then, and the first note made from either.
 * Create note asks for the title in the search, as every note made on the phone is named, and the note made then
 * shows in Plex and in the notes.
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

const typeTitle = async (canvas: HTMLElement, title: string) => {
  const field = within(canvas).getByRole('searchbox')
  await waitFor(() => expect(field).toHaveFocus())
  await userEvent.type(field, title)
}

/** A vault with no notes yet: Plex says so and offers to make the first note. */
export const AnEmptyVault: Story = {
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await expect(await plex.findByText('No notes in this vault')).toBeVisible()
    await expect(plex.getByRole('button', { name: 'Create note' })).toBeVisible()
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

/** Create note in the empty notes asks for the title in the search; the note made is listed. */
export const TheFirstNoteInTheNotes: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    const empty = await canvas.findByTestId('notes-empty')
    await userEvent.click(within(empty).getByRole('button', { name: 'Create note' }))
    await typeTitle(canvasElement, 'First steps')
    await userEvent.click(within(await canvas.findByTestId('note-list')).getByTestId('create-note'))
    await waitFor(() =>
      expect(
        within(canvas.getByTestId('note-list'))
          .getAllByTestId('file-row')
          .map((row) => row.dataset['path']),
      ).toStrictEqual(['First steps.md']),
    )
    await expect(canvas.queryByTestId('notes-empty')).toBeNull()
  },
}
