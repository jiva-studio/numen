import type { Meta, StoryObj } from '@storybook/vue3-vite'
import SyncBadge from './SyncBadge.vue'
import '../../styles.css'

const meta = {
  title: 'Plugins/Numen Sync/Badge',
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
}

export const Waiting: Story = {
  args: {
    phase: 'waiting',
  },
}

export const Synced: Story = {
  args: {
    phase: 'synced',
  },
}
