/** The picture of the related names under a node of the plex, in a tab of the window. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { fn } from 'storybook/test'
import { Waypoints } from '@lucide/vue'
import type { RelatedName } from '../types'
import RelatedNames from './RelatedNames.vue'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Plex Related Names',
  component: RelatedNames,
  args: { names: [], onChoose: fn() },
} satisfies Meta<typeof RelatedNames>

export default meta
type Story = StoryObj<typeof meta>

/** The notes around Entropy, drawn as a stand-in for the plex the view is a slot of. */
const PLEX_NODES = [
  { title: 'Thermodynamics', x: -90, y: -120, relation: 'parent' },
  { title: 'Information theory', x: 90, y: -120, relation: 'parent' },
  { title: "Maxwell's demon", x: -190, y: 0, relation: 'jump' },
  { title: "Landauer's principle", x: 190, y: 0, relation: 'jump' },
  { title: 'The second law', x: -170, y: 140, relation: 'child' },
  { title: 'Heat death', x: 0, y: 140, relation: 'child' },
  { title: 'Free energy', x: 170, y: 140, relation: 'child' },
] as const

const NODE_BOX =
  'position:absolute;inline-size:150px;block-size:36px;box-sizing:border-box;display:grid;' +
  'place-items:center;border-radius:0.375rem;font-size:var(--numen-font-size)'

const PLEX_HELPERS = {
  nodes: PLEX_NODES,
  getNodeStyle: (x: number, y: number, relation: string) =>
    `${NODE_BOX};left:calc(50% + ${x - 75}px);top:calc(45% + ${y - 18}px);` +
    `background:var(--numen-raised);color:var(--numen-ink);` +
    `border:1.5px solid var(--numen-relation-${relation})`,
  focusStyle:
    `${NODE_BOX};left:calc(50% - 75px);top:calc(45% - 18px);` +
    'background:var(--numen-accent);color:var(--numen-accent-ink);border:none',
  getBelowStyle: (x: number, y: number) =>
    `position:absolute;inline-size:12rem;left:calc(50% + ${x - 96}px);top:calc(45% + ${y + 22}px);` +
    'display:flex;justify-content:center;z-index:1',
}

const renderBoard = (view: string) => `
  <div class="numen" style="position:relative;block-size:100%;overflow:hidden;background:var(--numen-surface);font-family:var(--numen-font-sans)">
    <svg style="position:absolute;left:50%;top:45%;overflow:visible" width="1" height="1" aria-hidden="true">
      <line v-for="node in nodes" :key="node.title" x1="0" y1="0" :x2="node.x" :y2="node.y" style="stroke:var(--numen-edge);stroke-width:1.5" />
    </svg>
    <div v-for="node in nodes" :key="node.title" :style="getNodeStyle(node.x, node.y, node.relation)">{{ node.title }}</div>
    ${view}
  </div>
`

const PLEX_FRAME = {
  place: 'tab',
  tab: { title: 'Entropy', icon: Waypoints },
  note: 'after',
  share: 0.62,
  selected: 'Physics/Entropy.md',
}

const childOf =
  (parent: string) =>
  (title: string): RelatedName => ({
    path: `Physics/${title}.md`,
    title,
    relation: 'child',
    label: `${title}, child of ${parent}`,
  })

/** The children of a note written under its node, in a plex tab of the window. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: PLEX_FRAME,
    screenshot: [{ name: 'names' }],
  },
  args: {
    names: ['Clausius inequality', 'Carnot cycle', 'Heat engines'].map(childOf('The second law')),
  },
  render: (args) => ({
    components: { RelatedNames },
    setup: () => ({ args, ...PLEX_HELPERS }),
    template: renderBoard(`
      <div :style="focusStyle">Entropy</div>
      <div :style="getBelowStyle(-170, 140)"><RelatedNames v-bind="args" /></div>
    `),
  }),
}
