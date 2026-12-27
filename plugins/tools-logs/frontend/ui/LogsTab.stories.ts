/**
 * The Logs tab over a stream of invented entries. Also the test corpus: each story is run in a
 * browser by `@storybook/addon-vitest`.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { LogEntry } from '@numen/plugin-sdk'
import { createLogHost, buildEntry, getRows } from '../fixtures/logs'
import { createLogsView } from '../model/logs'
import LogsTab from './LogsTab.vue'
import '../styles.css'

const ENTRIES: readonly LogEntry[] = [
  buildEntry(0, {
    level: 'info',
    source: 'core',
    message: 'Vault opened',
    properties: { vault: 'Garden notes', notes: '412' },
  }),
  buildEntry(1, {
    level: 'debug',
    source: 'index',
    message: 'Index query',
    properties: {
      sql: 'SELECT path, title FROM notes WHERE folder = ? ORDER BY title LIMIT 50',
    },
  }),
  buildEntry(2, {
    level: 'info',
    source: 'org.example.seeds',
    message: 'Seed list refreshed',
    properties: { count: '38' },
  }),
  buildEntry(4, {
    level: 'warning',
    source: 'org.example.seeds',
    message: 'Sowing calendar missing for one bed',
    properties: {
      bed: '"Raised bed 3"',
    },
  }),
  buildEntry(7, {
    level: 'error',
    source: 'org.example.weather',
    message: 'Forecast service did not answer',
    properties: {
      attempt: '3',
      reply: '{"status":503,"retryAfter":30}',
    },
  }),
  buildEntry(9, {
    level: 'info',
    source: 'core',
    message: 'Note saved',
    properties: { path: 'Plans/Spring planting.md' },
  }),
]

const meta = {
  title: 'Plugins/Logs/Tab',
  parameters: { layout: 'fullscreen' },
  render: () => ({
    components: { LogsTab },
    setup: () => {
      const controller = createLogsView(createLogHost(ENTRIES))
      controller.start()
      return { state: controller.view }
    },
    template: `<div class="numen h-screen"><LogsTab :state="state" /></div>`,
  }),
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The entries newest first, the failed request opened to its properties. */
export const Streaming: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(ENTRIES.length))
    await expect(getRows(canvasElement)[0]).toHaveTextContent('Note saved')
    await userEvent.click(canvas.getByRole('button', { name: /Forecast service did not answer/ }))
    await waitFor(() =>
      expect(canvas.getByRole('button', { expanded: true })).toHaveTextContent(
        'Forecast service did not answer',
      ),
    )
    await expect(canvas.getByText('retryAfter', { exact: false })).toBeVisible()
  },
}

/** Only the warnings, after the person turns off the other levels. */
export const FiltersByLevel: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(ENTRIES.length))
    const shown = within(canvas.getByRole('group', { name: 'Show levels' }))
    for (const name of ['Debug', 'Info', 'Error']) {
      await userEvent.click(shown.getByRole('button', { name }))
      await expect(shown.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false')
    }
    await expect(shown.getByRole('button', { name: 'Warning' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(1))
    await expect(getRows(canvasElement)[0]).toHaveTextContent('Sowing calendar missing')
  },
}
