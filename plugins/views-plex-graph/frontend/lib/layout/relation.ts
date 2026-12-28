/**
 * Every relation a node can take, declared once. Everything that varies with a
 * relation — side and lean — is derived from this table.
 */

import type { PlexRelation } from '../plexGraph'
import { t } from '../t'

export type Lean = 'up' | 'down'

/** On a side shared with relations of another `lean`, `up` puts the notes of the relation on the row of the focus and the rows over it, and the others under it. */
export interface RelationDescriptor {
  readonly grows: 'up' | 'down' | 'left' | 'right'
  readonly lean: Lean | null
}

export const RELATIONS = {
  parent: { grows: 'up', lean: null },
  child: { grows: 'down', lean: null },
  jump: { grows: 'left', lean: 'down' },
  reference: { grows: 'left', lean: 'up' },
  sibling: { grows: 'right', lean: null },
} as const satisfies Record<PlexRelation, RelationDescriptor>

export const RELATION_NAMES = Object.keys(RELATIONS) as readonly PlexRelation[]

/** One relation, by name: `parent`, `jump`. */
export const getRelationName = (relation: PlexRelation): string => t(`relation.${relation}`)

/** The relations that left nodes out, each with how many. */
export const getOverflowCounts = (
  overflow: Readonly<Partial<Record<PlexRelation, number>>>,
): [PlexRelation, number][] =>
  (Object.entries(overflow) as [PlexRelation, number][]).filter(([, count]) => count > 0)

/** `3 children`, `1 jump`. */
export const formatCount = (relation: PlexRelation, count: number): string =>
  t(`overflow.${relation}`, { count })
