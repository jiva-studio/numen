/**
 * The home screen as the store listings show it, with nothing to warn about: tools/store-shots takes a picture of each
 * story.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { focusInPlex, getButton, openNote, openView } from '@/testing/home'
import { PHONE_STORY, type PhoneKnobs } from '@/testing/home/phoneStory'

const meta: Meta<PhoneKnobs> = {
  title: 'Screenshots/Phone/Google Play/Home screen',
  ...PHONE_STORY,
  parameters: { trouble: { health: [] } },
}

export default meta
type Story = StoryObj<PhoneKnobs>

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

/** A chat opened from the list, at its first question, with the message field open from the start. */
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
    const question = page.getByText('What did we decide about offline sync?')
    question.scrollIntoView({ block: 'center' })
    await waitFor(() => expect(question).toBeVisible())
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
