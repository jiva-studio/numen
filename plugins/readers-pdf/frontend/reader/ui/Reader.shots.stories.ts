/** The picture of the PDF reader in the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { BookOpen } from '@lucide/vue'
import { renderBook } from '../fixtures/scannedBook'
import { Reading } from './ReaderManual.shots.stories'

const meta = {
  title: 'Screenshots/Desktop/Plugins/PDF reader',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The book in a tab of the window, beside the note that cites the page. */
export const InTheWindow: Story = {
  ...Reading,
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Boltzmann 1877', icon: BookOpen },
      otherTabs: [{ title: 'Shannon 1948', icon: BookOpen }],
      note: 'after',
      share: 0.55,
      notePath: 'Physics/The second law.md',
      selected: 'Reading/Boltzmann 1877.pdf',
    },
    screenshot: [{ name: 'reader' }],
  },
  render: renderBook('100%'),
}
