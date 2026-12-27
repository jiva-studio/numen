/** The picture of the plex with the menu of a node, for the manual. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { getVisibleFraction } from '@numen/ui/testing'
import { expect, waitFor, within } from 'storybook/test'
import {
  ArrowRightLeft,
  Bot,
  Copy,
  CornerDownRight,
  CornerLeftUp,
  FileText,
  FolderOpen,
  Trash2,
  Type,
  Waypoints,
} from '@lucide/vue'
import { ref } from 'vue'
import { Menu, type MenuItem } from '@numen/ui'
import { WIDE } from '../fixtures/entropy'
import { RELATION_NAMES } from '../lib/layout/relation'
import type { PlexGraph, PlexRelation } from '../lib/plexGraph'
import Plex from './Plex.vue'

/**
 * The menu items of a node, in display groups: open the note, file actions,
 * create from it in the plex, agent actions, and removal from the vault.
 */
const MENU: readonly MenuItem[] = [
  { id: 'app:file.open', text: 'Open note', group: 'open' },
  { id: 'travel', text: 'Show note in plex', group: 'open' },
  { id: 'app:file.copyPath', text: 'Copy note path', group: 'file' },
  { id: 'reveal', text: 'Show note in file tree', group: 'file' },
  { id: 'app:note.createChild', text: 'Create child note', group: 'plex' },
  { id: 'app:note.createParent', text: 'Create parent note', group: 'plex' },
  { id: 'app:note.createJump', text: 'Create jump note', group: 'plex' },
  { id: 'app:note.rename', text: 'Rename note', group: 'plex' },
  { id: 'ask', text: 'Ask agent about note', group: 'agent' },
  { id: 'app:file.remove', text: 'Move to trash', group: 'remove' },
]

const MENU_ICONS: Readonly<Record<string, typeof Waypoints>> = {
  read: FileText,
  travel: Waypoints,
  copy: Copy,
  reveal: FolderOpen,
  child: CornerDownRight,
  parent: CornerLeftUp,
  jump: ArrowRightLeft,
  title: Type,
  ask: Bot,
  remove: Trash2,
}

const menuIcon = (id: string) => MENU_ICONS[id]

interface MapScreen {
  readonly creatable?: readonly PlexRelation[]
  readonly menu?: { x: number; y: number } | null
}

const map = ({ creatable = [], menu = null }: MapScreen) => ({
  components: { Plex, Menu },
  setup() {
    const graph = ref<PlexGraph>(WIDE)
    return { graph, creatable, menu, MENU, menuIcon }
  },
  template: `
    <div style="height: 100vh">
      <Plex
        :graph="graph"
        :drag="{ creatable }"
        :look="{ duration: 420 }"
      />
      <Menu v-if="menu" :items="MENU" :at="menu" is-open name="What can be done to this note">
        <template #icon="{ id }">
          <component
            :is="menuIcon(id)"
            v-if="menuIcon(id)"
            style="inline-size: 100%; block-size: 100%; stroke-width: 1.75; opacity: 0.75"
          />
        </template>
      </Menu>
    </div>
  `,
})

const meta = {
  title: 'Screenshots/Desktop/Manual/Plex map',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The map with the menu open on a node. */
export const Mapping: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'plex', app: 'docs' }],
  },
  render: () =>
    map({
      creatable: RELATION_NAMES,
      // Position of a node at the trailing side, clear of the map.
      menu: { x: 902, y: 396 },
    }),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(within(canvasElement).getAllByLabelText(/, focus$/)).toHaveLength(1))

    // The menu opens on a node and is entirely inside the viewport.
    const menu = within(document.body).getByRole('menu', {
      name: 'What can be done to this note',
    })
    await expect(await getVisibleFraction(menu)).toBe(1)
    await expect(within(menu).getAllByRole('menuitem').length).toBeGreaterThan(0)
  },
}
