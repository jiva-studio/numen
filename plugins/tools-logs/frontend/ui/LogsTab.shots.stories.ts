/** The picture of the Logs tab in the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { ScrollText } from '@lucide/vue'
import type { LogEntry } from '@numen/plugin-sdk'
import { createLogHost, buildEntry, getRows } from '../fixtures/logs'
import { createLogsView } from '../model/logs'
import LogsTab from './LogsTab.vue'
import '../styles.css'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Logs',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

const VAULT_ENTRIES: readonly LogEntry[] = [
  buildEntry(0, {
    level: 'info',
    source: 'core',
    message: 'Vault opened',
    properties: { vault: 'Physics', notes: '84' },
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
    source: 'md.numen.engines.embeddings',
    message: 'Embedded the changed notes',
    properties: { chunks: '38' },
  }),
  buildEntry(4, {
    level: 'warning',
    source: 'md.numen.readers.pdf',
    message: 'Page without a text layer',
    properties: {
      file: '"Reading/Boltzmann 1877.pdf"',
      page: '373',
    },
  }),
  buildEntry(7, {
    level: 'error',
    source: 'md.numen.engines.transcription',
    message: 'Transcriber did not answer',
    properties: {
      attempt: '3',
      reply: '{"status":503,"retryAfter":30}',
    },
  }),
  buildEntry(9, {
    level: 'info',
    source: 'core',
    message: 'Note saved',
    properties: { path: 'Physics/Entropy.md' },
  }),
]

/** The Logs tab in the window, the failed request opened to its properties. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Logs', icon: ScrollText },
      note: 'before',
      share: 0.62,
      notePath: 'Computation/Error-correcting codes.md',
    },
    screenshot: [{ name: 'logs' }],
  },
  render: () => ({
    components: { LogsTab },
    setup: () => {
      const controller = createLogsView(createLogHost(VAULT_ENTRIES))
      controller.start()
      return { state: controller.view }
    },
    template: '<div class="numen h-full"><LogsTab :state="state" /></div>',
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() => expect(getRows(canvasElement)).toHaveLength(VAULT_ENTRIES.length))
    await userEvent.click(canvas.getByRole('button', { name: /Transcriber did not answer/ }))
    await expect(canvas.getByText('retryAfter', { exact: false })).toBeVisible()
  },
}
