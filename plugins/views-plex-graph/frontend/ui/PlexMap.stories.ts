/** The lines of the plex: every pair of notes a line joins, with its words and its arrowheads. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, waitFor, within } from 'storybook/test'
import { ref } from 'vue'
import { createLine, createNode } from '../fixtures/entropy'
import type { PlexEdge, PlexGraph } from '../lib/plexGraph'
import Plex from './Plex.vue'

const createPair = (from: string, to: string, texts: readonly [string, string]): PlexEdge => ({
  from,
  to,
  labels: texts.map((text) => ({ text })),
  arrows: ['to', 'from'],
})

const meta = {
  title: 'Plugins/Plex Graph/Map',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

/**
 * Every kind of line the plex draws, each with a record pointing at one end:
 * the focus with a parent, a child and a jump; two siblings; two children. A
 * parent and a sibling have a record written by each note, one at either end of
 * their line. A line with a record and no arrowhead is the last.
 */
const EVERY_LINE: PlexGraph = {
  nodes: [
    createNode('focus', 'Entropy', 'focus'),
    createNode('thermodynamics', 'Thermodynamics', 'parent'),
    createNode('second-law', 'The second law', 'child'),
    createNode('heat-death', 'Heat death', 'child'),
    createNode('demon', "Maxwell's demon", 'jump'),
    createNode('temperature', 'Temperature', 'sibling'),
    createNode('pressure', 'Pressure', 'sibling'),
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
