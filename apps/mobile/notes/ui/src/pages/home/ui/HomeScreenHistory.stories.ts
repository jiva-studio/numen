import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { getButton, openView } from '@/testing/home'
import { PHONE_STORY, type PhoneKnobs } from '@/testing/home/phoneStory'

const meta: Meta<PhoneKnobs> = {
  title: 'Screens/Phone/Home/History',
  ...PHONE_STORY,
  parameters: { trouble: { health: [] } },
}

export default meta
type Story = StoryObj<PhoneKnobs>

const findHistory = async (canvasElement: HTMLElement) =>
  within(await within(canvasElement).findByTestId('history-page'))

const openHistory = async (canvasElement: HTMLElement) => {
  await openView(canvasElement, 'Notes')
  await userEvent.click(await within(canvasElement).findByRole('button', { name: 'More' }))
  return findHistory(canvasElement)
}

export const MoreBesideRecent: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    await expect(await within(canvasElement).findByRole('button', { name: 'More' })).toBeVisible()
  },
}

export const TheHistory: Story = {
  play: async ({ canvasElement }) => {
    const page = await openHistory(canvasElement)
    await expect(await page.findByRole('region', { name: 'Today' })).toBeVisible()
    await expect(page.getByText('Numen changed 3 files')).toBeVisible()
  },
}

export const AnAgentRunOpened: Story = {
  play: async ({ canvasElement }) => {
    const page = await openHistory(canvasElement)
    await userEvent.click(await page.findByRole('button', { name: /^Numen changed 3 files/ }))
    await expect(await page.findByRole('button', { name: /^Launch checklist/ })).toBeVisible()
  },
}

/** The agent run of today and the two of yesterday are open, with a gap between them. */
export const SeveralRunsOpened: Story = {
  play: async ({ canvasElement }) => {
    const page = await openHistory(canvasElement)
    await page.findByRole('region', { name: 'Yesterday' })
    for (const run of page.getAllByTestId('history-run')) await userEvent.click(run)
    await expect(await page.findAllByRole('button', { name: /^Anna Weber/ })).toHaveLength(1)
  },
}

export const BackFromANote: Story = {
  play: async ({ canvasElement }) => {
    const page = await openHistory(canvasElement)
    await userEvent.click(await page.findByRole('button', { name: /^Numen changed 3 files/ }))
    await userEvent.click(await page.findByRole('button', { name: /^Launch checklist/ }))
    await userEvent.click(getButton(canvasElement, 'Back'))
    const again = await findHistory(canvasElement)
    await expect(await again.findByRole('button', { name: /^Launch checklist/ })).toBeVisible()
  },
}
