import type { Clock, MenuItem, Position } from '@numen/ui'
import type { NodeIdFactory } from '../lib/edit'
import type { WindowEdge } from '../lib/edges'
import type { Tab, TabId } from '../lib/node'

/** The menu of a tab: the tab it was requested on, where, and the rows the caller gives it. */
export interface TabMenu {
  readonly tab: TabId
  readonly at: Position
  readonly items: readonly MenuItem[]
  readonly name: string
}

export interface WorkspaceLayoutProps {
  tabs: readonly Tab[]
  tabsPosition?: 'top' | 'bottom'
  createId?: NodeIdFactory | undefined
  edge?: number
  threshold?: number
  minimum?: number
  handleLabel: string
  clock?: Clock
  windowEdge?: WindowEdge | undefined
  tabMenu?: TabMenu | null | undefined
}
