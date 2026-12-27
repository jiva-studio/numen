/**
 * A finger on the plex of the phone: resting on a note and dragging makes a line to a new note, or to a note the vault
 * has, whose title is typed where the finger is lifted; a quick move sideways goes to the next view.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getPointerPosition } from '@numen/ui/testing'
import { createNote } from '@/testing/home/fixtures/entries'
import { lowerKeyboard, raiseKeyboard, type KeyboardEffect } from '@/testing/home/fixtures/keyboard'
import {
  dragLineFromNote,
  getScreenPosition,
  swipeFromNote,
  reportTouchPoints,
} from '@/testing/home/fixtures/touch'
import type { StoryVault } from '@/testing/home/fixtures/vaults'
import { PHONE_STORY } from '@/testing/home/phoneStory'

/** One note, so every place around it is free for a new one. */
const GARDEN: readonly StoryVault[] = [
  {
    id: 'garden',
    name: 'Garden',
    home: 'Garden.md',
    entries: [createNote('Garden.md', ['# Garden'])],
  },
]

/** Two vaults, each with a note whose title starts with "Light"; the one of the open vault is in a folder. */
const COAST: readonly StoryVault[] = [
  {
    id: 'coast',
    name: 'Coast',
    home: 'Harbour.md',
    entries: [
      createNote('Harbour.md', ['# Harbour']),
      createNote('trips/Lighthouse.md', ['# Lighthouse']),
    ],
  },
  {
    id: 'workshop',
    name: 'Workshop',
    home: 'Light bulbs.md',
    entries: [createNote('Light bulbs.md', ['# Light bulbs'])],
  },
]

const meta: Meta = {
  title: 'Screens/Phone/Home/Drag on the plex',
  tags: ['behavior'],
  ...PHONE_STORY,
  parameters: { onPhone: GARDEN },
  beforeEach: () => {
    const restoreScreen = reportTouchPoints()
    return () => {
      restoreScreen()
      lowerKeyboard()
    }
  },
}

export default meta
type Story = StoryObj

const getView = (canvasElement: HTMLElement, name: string) =>
  within(canvasElement).getByLabelText(name, { selector: 'section[aria-hidden]' })

const findNote = async (canvasElement: HTMLElement, title = 'Garden') => {
  const note = await within(canvasElement).findByLabelText(`${title}, focus`)
  await waitFor(() => expect(note).toBeVisible())
  return note
}

const findTitleField = async (canvasElement: HTMLElement) =>
  within(await within(canvasElement).findByLabelText('New thought')).getByRole('combobox', {
    hidden: true,
  })

const getElementAt = ({ clientX, clientY }: { clientX: number; clientY: number }) =>
  document.elementFromPoint(clientX, clientY)

const nameNoteUnderKeyboard = async (canvasElement: HTMLElement, effect: KeyboardEffect) => {
  const place = getScreenPosition(canvasElement, 0.5, 0.75)
  await dragLineFromNote(await findNote(canvasElement), place)
  const field = await findTitleField(canvasElement)
  await expect(getElementAt(place)).toBe(field)

  raiseKeyboard(canvasElement, effect)

  await waitFor(() => expect(getElementAt(getPointerPosition(field))).toBe(field))
}

/** The keyboard makes the page shorter, as on Android: the title field moves up and stays in reach. */
export const KeepsTheTitleFieldOnAShorterPage: Story = {
  play: ({ canvasElement }) => nameNoteUnderKeyboard(canvasElement, 'shortens the page'),
}

/** The keyboard covers the foot of the page, as on iOS: the title field moves up and stays in reach. */
export const KeepsTheTitleFieldAboveTheKeyboard: Story = {
  play: ({ canvasElement }) => nameNoteUnderKeyboard(canvasElement, 'covers the page'),
}

/** A line dragged sideways from a note asks for the title of the new note, and Plex stays the view. */
export const StaysOnPlexWhenALineIsDraggedSideways: Story = {
  play: async ({ canvasElement }) => {
    const place = getScreenPosition(canvasElement, 0.15, 0.5)
    await dragLineFromNote(await findNote(canvasElement), place)
    await findTitleField(canvasElement)
    await expect(getView(canvasElement, 'Plex')).not.toHaveAttribute('inert')
    await expect(getView(canvasElement, 'Notes')).toHaveAttribute('inert')
  },
}

/** A quick move sideways that starts on a note goes to the notes and makes no new note. */
export const GoesToTheNotesOnASwipe: Story = {
  play: async ({ canvasElement }) => {
    const place = getScreenPosition(canvasElement, 0.15, 0.5)
    await swipeFromNote(await findNote(canvasElement), place)
    await waitFor(() => expect(getView(canvasElement, 'Notes')).not.toHaveAttribute('inert'))
    await expect(getView(canvasElement, 'Plex')).toHaveAttribute('inert')
    await expect(within(canvasElement).queryByLabelText('New thought')).toBeNull()
  },
}

/** A typed part of a title lists the note of the open vault; choosing it links the note and makes no other. */
export const LinksANoteTheVaultHas: Story = {
  parameters: { onPhone: COAST },
  play: async ({ canvasElement, loaded }) => {
    const { getEntries } = loaded['phone'] as { getEntries: () => StoryVault['entries'] }
    const place = getScreenPosition(canvasElement, 0.5, 0.75)
    await dragLineFromNote(await findNote(canvasElement, 'Harbour'), place)
    const field = await findTitleField(canvasElement)
    const popover = within(await within(canvasElement).findByLabelText('New thought'))

    await userEvent.type(field, 'Light')

    await waitFor(() =>
      expect(popover.getAllByRole('option').map((option) => option.textContent.trim())).toEqual([
        'Create "Light"',
        'Lighthouse',
      ]),
    )
    await userEvent.click(popover.getByRole('option', { name: 'Lighthouse' }))

    await expect(await within(canvasElement).findByLabelText('Lighthouse, child')).toBeVisible()
    await expect(getEntries().map((entry) => entry.path)).toEqual([
      'Harbour.md',
      'trips/Lighthouse.md',
    ])
  },
}
