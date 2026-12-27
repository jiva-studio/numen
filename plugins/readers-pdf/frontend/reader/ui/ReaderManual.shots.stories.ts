/** The picture of the reader in the manual: a scanned book open where a search found something. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor } from 'storybook/test'
import { BOOK_FIRST, renderBook } from '../fixtures/scannedBook'

const meta = {
  title: 'Screenshots/Desktop/Manual/Reader',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The book open at the page the search landed on. */
export const Reading: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'reader', app: 'docs' }],
  },
  render: renderBook('100vh'),
  play: async ({ canvasElement }) => {
    // Reading means the document is open at the page the search landed on,
    // with the passage it found highlighted on it.
    await waitFor(async () => {
      const page = canvasElement.querySelector(`.reader__page[data-page="${BOOK_FIRST}"]`)
      await expect(page).not.toBeNull()
      await expect(page?.querySelectorAll('.reader__highlight').length).toBeGreaterThan(0)
    })
  },
}
