/** The picture of the running tasks in the title bar of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { createTask } from '../testing/tasks'
import TasksStatus from './TasksStatus.vue'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Tasks',
  component: TasksStatus,
  parameters: { layout: 'fullscreen' },
  args: { tasks: [] },
} satisfies Meta<typeof TasksStatus>

export default meta
type Story = StoryObj<typeof meta>

const INDEXING = [
  createTask({
    id: 'embed',
    label: 'Embed the notes of Physics',
    progress: { completedCount: 46, total: 84 },
    allowed: { cancel: true },
  }),
  createTask({
    id: 'transcribe',
    label: 'Transcribe Lecture 4.mp3',
    progress: { completedCount: 31, total: 50 },
    allowed: { cancel: true },
  }),
  createTask({
    id: 'ocr',
    label: 'Recognise the text of Boltzmann 1877.pdf',
    progress: { completedCount: 12, total: 40 },
    allowed: { cancel: true },
  }),
]

/** The chip in the title bar of the window, with the tasks of the vault open under it. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: "Physics/Szilard's engine.md" },
    screenshot: [{ name: 'status' }],
  },
  args: { tasks: INDEXING },
  render: (args) => ({
    components: { TasksStatus },
    setup: () => ({ args }),
    template: '<TasksStatus v-bind="args" />',
  }),
  play: async ({ canvasElement }) => {
    await userEvent.click(canvasElement.querySelector('.tasks-status__trigger')!)
    await waitFor(() => expect(canvasElement.querySelector('[role="dialog"]')).not.toBeNull())
  },
}
