/** The pictures of the plex in a tab of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { ref } from 'vue'
import { Waypoints } from '@lucide/vue'
import { WIDE } from '../fixtures/entropy'
import { RELATION_NAMES } from '../lib/layout/relation'
import type { PlexGraph } from '../lib/plexGraph'
import Plex from './Plex.vue'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Plex Graph',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The plex of the note in a tab of the window, beside the note itself. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Entropy', icon: Waypoints },
      note: 'after',
      share: 0.6,
      selected: 'Physics/Entropy.md',
    },
    screenshot: [{ name: 'map', over: '[aria-label="The second law, child"]' }],
  },
  render: () => ({
    components: { Plex },
    setup: () => ({ graph: ref<PlexGraph>(WIDE), creatable: RELATION_NAMES }),
    template: `
      <div style="height: 100%">
        <Plex :graph="graph" :drag="{ creatable }" :look="{ duration: 420 }" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(within(canvasElement).getAllByLabelText(/, focus$/)).toHaveLength(1))
  },
}

/** The note and its plex side by side, without the file tree, in the window of a Windows PC on the Numen Sync page. */
export const OnWindows: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Entropy', icon: Waypoints },
      note: 'before',
      share: 0.5,
      files: false,
      notePath: 'Physics/Entropy.md',
      platform: 'windows',
    },
    screenshot: [{ name: 'sync-note-plex-windows', plugin: 'numen-sync' }],
  },
  render: () => ({
    components: { Plex },
    setup: () => ({ graph: ref<PlexGraph>(WIDE), creatable: RELATION_NAMES }),
    template: `
      <div style="height: 100%">
        <Plex :graph="graph" :drag="{ creatable }" :look="{ duration: 420 }" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(within(canvasElement).getAllByLabelText(/, focus$/)).toHaveLength(1))
  },
}
