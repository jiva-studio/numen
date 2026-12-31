import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getPointerPosition, isBefore } from '@numen/ui/testing'
import { getButton, openView } from '@/testing/home'
import { createHistoryAgent } from '@/testing/home/fixtures/historySearch'
import { lowerKeyboard, raiseKeyboard } from '@/testing/home/fixtures/keyboard'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = {
  title: 'Screens/Phone/Chats/Chat search',
  ...PHONE_STORY,
  parameters: { trouble: { health: [], hasChatResults: true }, createAgent: createHistoryAgent },
}

export default meta
type Story = StoryObj

async function searchVault(canvas: HTMLElement) {
  await userEvent.click(getButton(canvas, 'Search Notebook'))
  await userEvent.type(within(canvas).getByRole('searchbox'), 'offline')
  const results = await within(canvas).findByRole('region', { name: 'Results' })
  await waitFor(() => expect(within(results).getAllByText('Atlas field guide')).toHaveLength(2))
  await waitFor(() => expect(within(results).getByText('Work')).toBeVisible())
  return results
}

export const MixedResults: Story = {
  play: async ({ canvasElement }) => {
    const results = await searchVault(canvasElement)
    await expect(within(results).getByRole('radio', { name: 'All' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
    await expect(within(results).queryByRole('radio', { name: 'Files' })).toBeNull()
    await expect(within(results).getAllByText('offline')[0]).toBeVisible()
  },
}

export const ResultsStayAboveTheBar: Story = {
  tags: ['behavior'],
  beforeEach: () => lowerKeyboard,
  play: async ({ canvasElement }) => {
    const bar = canvasElement.querySelector('.floating-bar')
    const backdrop = canvasElement.querySelector('.home-foot__fade')
    if (!bar || !backdrop) throw new Error('Missing floating bar')
    const results = await searchVault(canvasElement)
    await waitFor(() => expect(isBefore(results, backdrop, 'vertical')).toBe(true))

    raiseKeyboard(canvasElement, 'covers the page')
    const keyboard = within(canvasElement).getByTestId('keyboard')
    await waitFor(() => expect(isBefore(bar, keyboard, 'vertical')).toBe(true))
    await expect(isBefore(results, backdrop, 'vertical')).toBe(true)
    await expect(within(results).getByText('Work')).toBeVisible()
  },
}

export const ScrolledResults: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const results = await searchVault(canvasElement)
    const filters = within(results).getByRole('radio', { name: 'All' })
    const viewport = results.querySelector<HTMLElement>('.scroll-pane__viewport')
    if (!viewport) throw new Error('Missing search results viewport')
    const top = getPointerPosition(filters).clientY
    viewport.scrollTop = 95
    await waitFor(() => expect(viewport.scrollTop).toBeGreaterThan(0))
    await expect(getPointerPosition(filters).clientY).toBeCloseTo(top, 0)
  },
}

export const NotesOnly: Story = {
  play: async ({ canvasElement }) => {
    const results = await searchVault(canvasElement)
    const notes = within(results).getByRole('radio', { name: 'Notes' })
    await userEvent.click(notes)
    await waitFor(() => expect(notes).toHaveAttribute('aria-checked', 'true'))
    await waitFor(() => expect(within(results).queryByText('Atlas field guide')).toBeNull())
    await expect(within(results).getByText('Work')).toBeVisible()
  },
}

export const ChatList: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Chats')
    await expect(
      await within(canvasElement).findByRole('button', { name: /Atlas field guide/ }),
    ).toBeVisible()
  },
}

export const ChatListSearch: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Chats')
    await userEvent.click(getButton(canvasElement, 'Search chats'))
    await userEvent.type(within(canvasElement).getByRole('searchbox'), 'offline')
    await waitFor(() =>
      expect(canvasElement.querySelectorAll('.chats-view .chats-view__result')).toHaveLength(2),
    )
  },
}

export const ChatsOnly: Story = {
  play: async ({ canvasElement }) => {
    const results = await searchVault(canvasElement)
    const chats = within(results).getByRole('radio', { name: 'Chats' })
    await userEvent.click(chats)
    await waitFor(() => expect(chats).toHaveAttribute('aria-checked', 'true'))
    await waitFor(() => expect(within(results).getAllByText('Atlas field guide')).toHaveLength(2))
    await waitFor(() => expect(within(results).queryByText('Work')).toBeNull())
  },
}

export const SelectedMessage: Story = {
  play: async ({ canvasElement }) => {
    const results = await searchVault(canvasElement)
    await userEvent.click(getButton(results, /Atlas field guide.*Start with/))
    await waitFor(async () => {
      const message = canvasElement.querySelector('[aria-current="true"][data-message-id]')
      await expect(message).toBeVisible()
      await expect(message).toHaveTextContent('The map stays available')
    })
  },
}
