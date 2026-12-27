/** The picture of a table in the manual. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import Editor from './Editor.vue'
import { TABLE } from '../fixtures/markdown'

const meta = {
  title: 'Screenshots/Desktop/Manual/Table',
  component: Editor,
  parameters: {
    layout: 'fullscreen',
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  args: { modelValue: TABLE },
} satisfies Meta<typeof Editor>

export default meta
type Story = StoryObj<typeof meta>

/**
 * A table in isolation. Typing in a cell writes back to that cell only. Tab
 * moves between cells and adds a row at the end, Escape leaves the table, and
 * the buttons on its edges add a row or a column.
 */
export const Table: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'table', app: 'docs' }],
  },
  render: () => ({
    components: { Editor },
    setup: () => ({ text: TABLE }),
    template: '<Editor :model-value="text" class="h-screen bg-surface" />',
  }),
}
