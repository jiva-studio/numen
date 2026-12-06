import type { MenuTrigger } from '@numen/ui'
import type { NoteConnection } from '@numen/plugin-sdk'
import type { PlexRelation } from './plexGraph'

/** Position of the menu and the node it was requested on. */
export interface MenuRequest {
  readonly node: string | null
  readonly at: { x: number; y: number }
  readonly opening: MenuTrigger
}

/** Position of the quick link popover and the relation it connects. */
export interface QuickLinkRequest {
  readonly from: string
  readonly relation: PlexRelation
  readonly at: { readonly x: number; readonly y: number }
}

export interface LinkInspectorNode {
  readonly id: string
  readonly title: string
  readonly path: string
}

/**
 * Request to open the link inspector on the connection between two nodes. The
 * connection runs from the first node to the second.
 */
export interface LinkInspectorRequest {
  readonly nodeA: LinkInspectorNode
  readonly nodeB: LinkInspectorNode
  readonly connection: NoteConnection
  readonly at: { readonly x: number; readonly y: number }
}
