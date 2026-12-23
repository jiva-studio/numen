/**
 * A finger across the views of the phone: a move sideways goes to the next view, a move up scrolls the notes. The
 * finger is touch input of the browser itself, which may take a move for a scroll of its own, as on a phone.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { getBrowserPointerPosition, getPointerPosition } from '@numen/ui/testing'
import { openView } from '@/testing/home'
import { createNote } from './fixtures/entries'
import { getScreenPosition, reportTouchPoints } from './fixtures/touch'
import type { StoryVault } from './fixtures/vaults'
import { PHONE_STORY } from './phoneStory'

/** More notes than the screen has room for. */
const JOURNAL: readonly StoryVault[] = [
  {
    id: 'journal',
    name: 'Journal',
    home: 'Journal.md',
    entries: [
      createNote('Journal.md', ['# Journal']),
      ...Array.from({ length: 60 }, (_, index) =>
        createNote(`Day ${index + 101}.md`, [`# Day ${index + 101}`]),
      ),
    ],
  },
]

const meta: Meta = {
  title: 'Phone/Swipe between the views',
  ...PHONE_STORY,
  parameters: { onPhone: JOURNAL },
  beforeEach: () => reportTouchPoints(),
}

export default meta
type Story = StoryObj
type ViewName = 'Plex' | 'Notes' | 'Chats'

/** A place on the phone, as fractions of its screen. */
interface Place {
  readonly across: number
  readonly down: number
}

const LEFT = { across: 0.15, down: 0.25 }
const RIGHT = { across: 0.85, down: 0.25 }

const getView = (canvasElement: HTMLElement, name: ViewName) =>
  within(canvasElement).getByLabelText(name, { selector: 'section[aria-hidden]' })

const getCenter = (element: Element) => getPointerPosition(element).clientX

/** Waits until the view has slid in and fills the screen. */
const waitForView = async (canvasElement: HTMLElement, name: ViewName) => {
  const phone = within(canvasElement).getByTestId('phone')
  const view = getView(canvasElement, name)
  await waitFor(() => expect(view).not.toHaveAttribute('inert'))
  await waitFor(() => expect(getCenter(view)).toBeCloseTo(getCenter(phone), 0))
}

const getBrowserPosition = (canvasElement: HTMLElement, { across, down }: Place) => {
  const { clientX, clientY } = getScreenPosition(canvasElement, across, down)
  return getBrowserPointerPosition({ x: clientX, y: clientY })
}

/** The browser that can be sent touches: Chromium under vitest. The other engines and Storybook have no touch input. */
const findTouchBrowser = async () => {
  const browser = await import('vitest/browser').catch(() => null)
  return browser?.server.browser === 'chromium' ? browser : null
}

/** Opens the view, drags a finger over it, and returns whether the browser could be sent the touches. */
const dragOnView = async (canvasElement: HTMLElement, name: ViewName, from: Place, to: Place) => {
  const browser = await findTouchBrowser()
  if (!browser) return false
  await openView(canvasElement, name)
  await waitForView(canvasElement, name)
  await browser.commands.dragFinger(
    getBrowserPosition(canvasElement, from),
    getBrowserPosition(canvasElement, to),
  )
  return true
}

/** A swipe to the left on Plex opens the notes. */
export const GoesFromPlexToNotes: Story = {
  play: async ({ canvasElement }) => {
    if (await dragOnView(canvasElement, 'Plex', RIGHT, LEFT))
      await waitForView(canvasElement, 'Notes')
  },
}

/** A swipe to the right on a long list of notes opens Plex. */
export const GoesFromNotesToPlex: Story = {
  play: async ({ canvasElement }) => {
    if (await dragOnView(canvasElement, 'Notes', LEFT, RIGHT))
      await waitForView(canvasElement, 'Plex')
  },
}

/** A swipe to the left on a long list of notes opens the chats. */
export const GoesFromNotesToChats: Story = {
  play: async ({ canvasElement }) => {
    if (await dragOnView(canvasElement, 'Notes', RIGHT, LEFT))
      await waitForView(canvasElement, 'Chats')
  },
}

/** A swipe to the right on the chats opens the notes. */
export const GoesFromChatsToNotes: Story = {
  play: async ({ canvasElement }) => {
    if (await dragOnView(canvasElement, 'Chats', LEFT, RIGHT))
      await waitForView(canvasElement, 'Notes')
  },
}

/** A finger moved up a long list of notes scrolls it, and Notes stays the view. */
export const ScrollsTheNotesUnderAFinger: Story = {
  play: async ({ canvasElement }) => {
    const row = await within(canvasElement).findByRole('button', { name: /^Day 101/, hidden: true })
    const top = getPointerPosition(row).clientY
    const from = { across: 0.5, down: 0.7 }
    const to = { across: 0.5, down: 0.3 }
    if (!(await dragOnView(canvasElement, 'Notes', from, to))) return
    await waitFor(() => expect(getPointerPosition(row).clientY).toBeLessThan(top - 100))
    await waitForView(canvasElement, 'Notes')
    await expect(getView(canvasElement, 'Plex')).toHaveAttribute('inert')
    await expect(getView(canvasElement, 'Chats')).toHaveAttribute('inert')
  },
}
