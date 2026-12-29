import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openView } from '@/testing/home'
import { PHONE_STORY, type PhoneKnobs } from '@/testing/home/phoneStory'

const meta: Meta<PhoneKnobs> = {
  title: 'Screens/Phone/Home/History',
  ...PHONE_STORY,
  parameters: { trouble: { health: [] } },
}

export default meta
type Story = StoryObj<PhoneKnobs>

const findHistory = (canvasElement: HTMLElement) =>
  waitFor(() => {
    const root = canvasElement.querySelector('.plugin-pane-md-numen-tools-history')?.shadowRoot
    const page = root?.querySelector<HTMLElement>('[data-testid="history-page"]')
    if (!page) throw new Error('the history is not drawn')
    return within(page)
  })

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
    await expect(page.getByRole('button', { name: /^Launch checklist/ })).toBeVisible()
  },
}

export const BackFromANote: Story = {
  play: async ({ canvasElement }) => {
    const page = await openHistory(canvasElement)
    await userEvent.click(await page.findByRole('button', { name: /^Numen changed 3 files/ }))
    await userEvent.click(page.getByRole('button', { name: /^Launch checklist/ }))
    await userEvent.click(getButton(canvasElement, 'Back'))
    const again = await findHistory(canvasElement)
    await expect(again.getByRole('button', { name: /^Launch checklist/ })).toBeVisible()
  },
}
