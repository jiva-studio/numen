/** The picture of Todos: the tasks chip in the title bar of the window, opened. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { createFakeApi, createTask, SUMMARY } from '../../testing/fakeApi'
import { taskDoneLabel } from '../../words'
import TodosStatus from './TodosStatus.vue'

const TODAY = '2026-04-14'

const task = (path: string, line: number, text: string, due = '') =>
  createTask({ path, line, text, ...(due ? { due } : {}) })

/** The tasks a vault of physics notes has due. */
const PHYSICS = {
  overdue: {
    tasks: [
      task('Physics/Entropy.md', 31, 'Check the units in the Boltzmann formula', '2026-04-10'),
      task('Reading list.md', 4, 'Return Shannon 1948 to the library', '2026-04-12'),
    ],
    total: 2,
    revision: 1,
  },
  today: {
    tasks: [
      task(
        "Computation/Landauer's principle.md",
        12,
        'Work out kT ln 2 at room temperature',
        TODAY,
      ),
      task('Lectures/Lecture 4.md', 3, 'Correct the transcript of Lecture 4', TODAY),
      task("Physics/Maxwell's demon.md", 18, 'Add the Szilard engine', TODAY),
    ],
    total: 3,
    revision: 1,
  },
  nextSevenDays: {
    tasks: [
      task('Physics/Free energy.md', 7, 'Derive the Helmholtz form', '2026-04-16'),
      task('Reading list.md', 9, 'Read Bennett 1982', '2026-04-19'),
    ],
    total: 2,
    revision: 1,
  },
  none: {
    tasks: [task('Inbox.md', 2, 'Ask about the Gibbs paradox')],
    total: 1,
    revision: 1,
  },
}

const meta = {
  title: 'Screenshots/Desktop/Plugins/Tasks due',
  component: TodosStatus,
  parameters: { layout: 'fullscreen' },
  args: {
    summary: SUMMARY,
    api: createFakeApi({ tasks: PHYSICS }).api,
    getToday: () => TODAY,
    shown: { overdue: true, today: true, nextSevenDays: true, noDate: true },
    onOpen: fn(),
    onShowError: fn(),
  },
} satisfies Meta<typeof TodosStatus>

export default meta
type Story = StoryObj<typeof meta>

/** The chip in the title bar of the window, opened on the tasks due. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Reading list.md' },
    screenshot: [{ name: 'tasks-due' }],
  },
  render: (args) => ({
    components: { TodosStatus },
    setup: () => ({ args }),
    template: '<TodosStatus v-bind="args" />',
  }),
  play: async ({ canvasElement }) => {
    const chip = within(canvasElement).getByRole('button', { name: 'Tasks due: 8' })
    await userEvent.click(chip)
    await userEvent.unhover(chip)
    const lists = await within(document.body).findByRole('dialog', { name: 'Tasks due' })
    await waitFor(() =>
      expect(
        within(lists).getByRole('checkbox', { name: taskDoneLabel('Add the Szilard engine') }),
      ).toBeVisible(),
    )
  },
}
