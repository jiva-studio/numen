/** The plex of an invented note on entropy, which the pictures of the plex draw. */
import type { PlexEdge, PlexGraph, PlexNode } from '../lib/plexGraph'

export const createNode = (
  id: string,
  title: string,
  relation: PlexNode['relation'],
): PlexNode => ({
  id,
  title,
  relation,
})

const RELATED: readonly PlexNode[] = [
  createNode('thermodynamics', 'Thermodynamics', 'parent'),
  createNode('information', 'Information theory', 'parent'),
  createNode('second-law', 'The second law', 'child'),
  createNode('boltzmann', "Boltzmann's constant", 'child'),
  createNode('heat-death', 'Heat death', 'child'),
  createNode('free-energy', 'Free energy', 'child'),
  createNode('demon', "Maxwell's demon", 'jump'),
  createNode('shannon', 'Shannon 1948', 'jump'),
  createNode('temperature', 'Temperature', 'sibling'),
  createNode('pressure', 'Pressure', 'sibling'),
]

const LABELS: Readonly<Record<string, string>> = {
  thermodynamics: 'measures',
  'second-law': 'states',
  demon: 'costs',
}

export const createLine = (
  from: string,
  to: string,
  text: string,
  end: 'from' | 'to',
): PlexEdge => ({
  from,
  to,
  labels: [{ text }],
  arrows: [end],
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
  nodes: [createNode('focus', 'Entropy', 'focus'), ...neighbors],
  edges: neighbors.map(createEdge),
})

/** A wide graph: more nodes at the sides than in depth. */
export const WIDE = createGraph([
  ...RELATED,
  createNode('landauer', "Landauer's principle", 'jump'),
  createNode('carnot', 'Carnot cycle', 'jump'),
  createNode('volume', 'Volume', 'sibling'),
  createNode('work', 'Work', 'sibling'),
])
