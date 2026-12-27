/** The pictures of Numen Sync: the badge in the window, on a Mac and on a phone. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import SyncBadge from './SyncBadge.vue'
import { Synced, Syncing } from './SyncBadge.stories'
import '../../styles.css'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Sync badge',
  component: SyncBadge,
  args: {
    phase: 'synced',
  },
} satisfies Meta<typeof SyncBadge>

export default meta
type Story = StoryObj<typeof meta>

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
