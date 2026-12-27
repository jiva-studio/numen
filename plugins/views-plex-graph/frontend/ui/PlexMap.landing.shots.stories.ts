/** The picture of the plex with the tags of its notes, for the landing page. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { defineComponent, h, ref } from 'vue'
import { createNode, WIDE } from '../fixtures/entropy'
import { RELATION_NAMES } from '../lib/layout/relation'
import type { PlexGraph } from '../lib/plexGraph'
import Plex from './Plex.vue'

const meta = {
  title: 'Screenshots/Desktop/Landing/Plex map',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/** The wide graph with two references: a paper the note cites and a book that cites the note. */
const WITH_REFERENCES: PlexGraph = {
  nodes: [
    ...WIDE.nodes,
    createNode('clausius', 'Clausius 1865', 'reference'),
    createNode('feynman', 'Feynman Lectures', 'reference'),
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
