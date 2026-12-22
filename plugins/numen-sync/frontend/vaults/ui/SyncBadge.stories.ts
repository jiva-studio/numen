import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import SyncBadge from './SyncBadge.vue'
import { WORDS } from '../../words'
import '../../styles.css'

const meta = {
  title: 'NumenSync/Badge',
  component: SyncBadge,
  args: {
    phase: 'synced',
  },
  render: (args) => ({
    components: { SyncBadge },
    setup: () => ({ args }),
    template: `
      <div style="display: inline-flex; align-items: center; height: 2rem; padding: 0 0.5rem; background: var(--numen-raised);">
        <SyncBadge v-bind="args" />
      </div>
    `,
  }),
} satisfies Meta<typeof SyncBadge>

export default meta
type Story = StoryObj<typeof meta>

export const Syncing: Story = {
  args: {
    phase: 'syncing',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const status = canvas.getByRole('status', { name: WORDS.syncingDetail })
    await expect(status).toBeVisible()
    await expect(status).toHaveTextContent(WORDS.syncingLabel)
  },
}

export const Waiting: Story = {
  args: {
    phase: 'waiting',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const status = canvas.getByRole('status', { name: WORDS.statusWaiting })
    await expect(status).toHaveTextContent(WORDS.statusWaiting)
  },
}

export const Synced: Story = {
  args: {
    phase: 'synced',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const status = canvas.getByRole('status', { name: WORDS.syncedDetail })
    await expect(status).toBeVisible()
    await expect(status).toHaveTextContent(WORDS.syncedLabel)
  },
}

export const Hidden: Story = {
  args: {
    phase: 'hidden',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(canvas.queryByRole('status')).toBeNull()
  },
}

/** The badge in the title bar of the window while the vault syncs. */
export const InTheWindow: Story = {
  ...Syncing,
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Computation/Shannon entropy.md' },
    screenshot: [{ name: 'sync' }],
  },
  render: (args) => ({
    components: { SyncBadge },
    setup: () => ({ args }),
    template: '<SyncBadge v-bind="args" />',
  }),
}

/** The same vault on a Mac while it syncs. */
export const OnAMac: Story = {
  ...InTheWindow,
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'title-status', notePath: 'Computation/Shannon entropy.md', platform: 'mac' },
    screenshot: [{ name: 'sync-mac' }],
  },
}

/** The note on entropy on a Mac, the vault in step. */
export const EntropyOnAMac: Story = {
  ...InTheWindow,
  ...Synced,
  tags: [],
  parameters: {
    frame: { place: 'title-status', notePath: 'Physics/Entropy.md', platform: 'mac' },
  },
}

/** The note on a Mac without Numen Sync: the bar holds no status. */
export const EntropyWithoutSync: Story = {
  ...EntropyOnAMac,
  ...Hidden,
}

/** The same note once a line added on another device has arrived. */
export const EntropyChangedElsewhere: Story = {
  ...EntropyOnAMac,
  parameters: {
    frame: {
      place: 'title-status',
      notePath: 'Physics/Entropy.md',
      platform: 'mac',
      noteEdit: {
        below: '- Landauer, 1961 — what clearing one bit costs',
        added: '- A fair coin has one bit',
      },
    },
  },
}

/** The same note on a phone, where the vault is in step. */
export const OnAPhone: Story = {
  ...Synced,
  tags: ['screenshot'],
  parameters: {
    frame: { place: 'phone', notePath: 'Computation/Shannon entropy.md' },
    screenshot: [{ name: 'sync-note-phone', width: 320, height: 640 }],
  },
  render: (args) => ({
    components: { SyncBadge },
    setup: () => ({ args }),
    template: '<SyncBadge v-bind="args" />',
  }),
}
