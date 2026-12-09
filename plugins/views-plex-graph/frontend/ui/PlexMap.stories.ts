/**
 * The plex of a note on entropy: the map and the menu on a node. The manual and
 * the landing page take their plex images from these stories.
 */
import { getVisibleFraction } from '@numen/ui/testing'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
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
import { defineComponent, h, ref } from 'vue'
import { Menu, type MenuItem } from '@numen/ui'
import Plex from './Plex.vue'
import { RELATION_NAMES } from '../lib/layout/relation'
import type { PlexRelation, PlexEdge, PlexGraph, PlexNode } from '../lib/plexGraph'

const node = (id: string, title: string, relation: PlexNode['relation']): PlexNode => ({
  id,
  title,
  relation,
})

const RELATED: readonly PlexNode[] = [
  node('thermodynamics', 'Thermodynamics', 'parent'),
  node('information', 'Information theory', 'parent'),
  node('second-law', 'The second law', 'child'),
  node('boltzmann', "Boltzmann's constant", 'child'),
  node('heat-death', 'Heat death', 'child'),
  node('free-energy', 'Free energy', 'child'),
  node('demon', "Maxwell's demon", 'jump'),
  node('shannon', 'Shannon 1948', 'jump'),
  node('temperature', 'Temperature', 'sibling'),
  node('pressure', 'Pressure', 'sibling'),
]

const LABELS: Readonly<Record<string, string>> = {
  thermodynamics: 'measures',
  'second-law': 'states',
  demon: 'costs',
}

const createLine = (from: string, to: string, text: string, end: 'from' | 'to'): PlexEdge => ({
  from,
  to,
  labels: [{ text }],
  arrows: [end],
})

const createPair = (from: string, to: string, texts: readonly [string, string]): PlexEdge => ({
  from,
  to,
  labels: texts.map((text) => ({ text })),
  arrows: ['to', 'from'],
})

const createEdge = (neighbor: PlexNode): PlexEdge => {
  const label = LABELS[neighbor.id]
  if (neighbor.relation === 'sibling') return { from: 'thermodynamics', to: neighbor.id }
  if (neighbor.relation === 'parent' || neighbor.relation === 'jump') {
    return label
      ? createLine(neighbor.id, 'focus', label, 'from')
      : { from: neighbor.id, to: 'focus' }
  }
  return label ? createLine('focus', neighbor.id, label, 'to') : { from: 'focus', to: neighbor.id }
}

const createGraph = (neighbors: readonly PlexNode[]): PlexGraph => ({
  nodes: [node('focus', 'Entropy', 'focus'), ...neighbors],
  edges: neighbors.map(createEdge),
})

/** A wide graph: more nodes at the sides than in depth. */
const WIDE = createGraph([
  ...RELATED,
  node('landauer', "Landauer's principle", 'jump'),
  node('carnot', 'Carnot cycle', 'jump'),
  node('volume', 'Volume', 'sibling'),
  node('work', 'Work', 'sibling'),
])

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
  title: 'Plex/Map',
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

/** The wide graph with two references: a paper the note cites and a book that cites the note. */
const WITH_REFERENCES: PlexGraph = {
  nodes: [
    ...WIDE.nodes,
    node('clausius', 'Clausius 1865', 'reference'),
    node('feynman', 'Feynman Lectures', 'reference'),
  ],
  edges: [
    ...WIDE.edges,
    { from: 'focus', to: 'clausius', arrows: ['to'] },
    { from: 'focus', to: 'feynman', arrows: ['from'] },
  ],
}

/** The tags of the notes, each with the number of the tag color the taxonomy gives its name. */
const TAGS: Readonly<Record<string, readonly (readonly [string, number])[]>> = {
  focus: [
    ['Physics', 5],
    ['Information', 8],
  ],
  'second-law': [['Law', 8]],
  boltzmann: [['Statistics', 1]],
  'heat-death': [['Cosmology', 7]],
  'free-energy': [['Energy', 3]],
  demon: [['Thought experiment', 4]],
  shannon: [['Paper', 5]],
  landauer: [['Principle', 6]],
  temperature: [['Quantity', 6]],
  clausius: [
    ['Paper', 5],
    ['History', 5],
  ],
  feynman: [['Book', 6]],
}

const CHIP =
  'display:inline-flex;align-items:center;gap:0.25rem;padding:0.0625rem 0.375rem;border-radius:var(--numen-radius-pill);background:color-mix(in srgb, var(--tag) 18%, transparent);color:var(--numen-ink);white-space:nowrap'
const DOT = 'flex:none;inline-size:0.5rem;block-size:0.5rem;border-radius:50%;background:var(--tag)'

/** The tag chips the taxonomy draws in the slot under a node, for the note at `path`. */
const NodeTags = defineComponent({
  props: { path: { type: String, required: true } },
  setup: (props) => () => {
    const tags = TAGS[props.path] ?? []
    if (tags.length === 0) return null
    return h(
      'span',
      {
        'data-plex-tags': '',
        style:
          'display:flex;flex-wrap:wrap;justify-content:center;gap:var(--numen-node-gap);margin-block-start:var(--numen-node-gap);font-size:var(--numen-text-1);line-height:1.2',
      },
      tags.map(([tag, color]) =>
        h('span', { 'data-plex-tag': '', style: `${CHIP};--tag:var(--numen-tag-${color})` }, [
          h('span', { style: DOT }),
          h('span', tag),
        ]),
      ),
    )
  },
})

const TAG_WIDGETS = [{ key: 'md.numen.tools.taxonomy/view/plex-tags', component: NodeTags }]

const getPathOf = (id: string) => id

/** The map with the tags of the notes under their nodes and two references, as the landing page shows it. */
export const MappingWithTags: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [
      { name: 'window-graph', app: 'landing', over: '[aria-label="The second law, child"]' },
    ],
  },
  render: () => ({
    components: { Plex },
    setup: () => ({
      graph: ref<PlexGraph>(WITH_REFERENCES),
      creatable: RELATION_NAMES,
      widgets: { getPath: getPathOf, below: TAG_WIDGETS },
    }),
    template: `
      <div style="height: 100vh">
        <Plex :graph="graph" :drag="{ creatable }" :look="{ duration: 420 }" :widgets="widgets" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    await waitFor(() =>
      expect(canvasElement.querySelectorAll('.plex__node--reference')).toHaveLength(2),
    )
    await waitFor(() => expect(within(canvasElement).getByText('Thought experiment')).toBeVisible())
  },
}

/**
 * Every kind of line the plex draws, each with a record pointing at one end:
 * the focus with a parent, a child and a jump; two siblings; two children. A
 * parent and a sibling have a record written by each note, one at either end of
 * their line. A line with a record and no arrowhead is the last.
 */
const EVERY_LINE: PlexGraph = {
  nodes: [
    node('focus', 'Entropy', 'focus'),
    node('thermodynamics', 'Thermodynamics', 'parent'),
    node('second-law', 'The second law', 'child'),
    node('heat-death', 'Heat death', 'child'),
    node('demon', "Maxwell's demon", 'jump'),
    node('temperature', 'Temperature', 'sibling'),
    node('pressure', 'Pressure', 'sibling'),
  ],
  edges: [
    createLine('thermodynamics', 'focus', 'measures', 'from'),
    createLine('focus', 'second-law', 'states', 'to'),
    createLine('demon', 'focus', 'costs', 'to'),
    createPair('thermodynamics', 'pressure', ['includes', 'part of']),
    createLine('pressure', 'temperature', 'drives', 'to'),
    createLine('second-law', 'heat-death', 'leads to', 'to'),
    { from: 'focus', to: 'heat-death', labels: [{ text: 'is about' }] },
  ],
}

/**
 * The same arrowhead and the same label are drawn on a line whichever notes it joins. The room around a note is
 * at its most, 40, so every line is long enough for its words.
 */
export const EveryLine: Story = {
  render: () => ({
    components: { Plex },
    setup: () => ({ graph: ref(EVERY_LINE) }),
    template:
      '<div style="height: 100vh"><Plex :graph="graph" :drag="{ creatable: [] }" :look="{ duration: 0 }" :options="{ room: 40 }" /></div>',
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    for (const text of [
      'measures',
      'states',
      'costs',
      'includes',
      'part of',
      'drives',
      'leads to',
      'is about',
    ]) {
      await waitFor(() => expect(canvas.getAllByText(text).length).toBeGreaterThan(0))
    }
    await expect(canvasElement.querySelectorAll('.plex__edge-arrow')).toHaveLength(7)

    // The two records of one line are each read in the direction of their record.
    const getTextPath = (text: string) => {
      const href = canvas.getAllByText(text)[0]!.closest('textPath')!.getAttribute('href')!
      return canvasElement.ownerDocument.getElementById(href.slice(1)) as unknown as SVGPathElement
    }
    const one = { path: getTextPath('includes') }
    const two = { path: getTextPath('part of') }

    // The first record is read along the line from its note, the second back along it.
    const start = one.path.getPointAtLength(0)
    const end = two.path.getPointAtLength(two.path.getTotalLength())
    await expect(Math.hypot(start.x - end.x, start.y - end.y)).toBeLessThan(0.5)
  },
}

/** The plex of the note in a tab of the window, beside the note itself. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Entropy', icon: 'plex' },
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
      tab: { title: 'Entropy', icon: 'plex' },
      note: 'before',
      share: 0.5,
      files: false,
      notePath: 'Physics/Entropy.md',
      platform: 'windows',
    },
    screenshot: [{ name: 'sync-note-plex-windows', plugin: 'tools-sync' }],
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
