import type { Component, ComputedRef, Ref } from 'vue'
import type { MenuItem } from '@numen/ui'
import type { NoteConnection, PathRename } from '@numen/plugin-sdk'
import type { NoteGraph } from '../lib/noteGraph'
import type { PlexDestination, PlexGraph, PlexRelation } from '../lib/plexGraph'
import type { PlexLook } from './plexLook'
import type { LinkInspectorRequest, MenuRequest, QuickLinkRequest } from '../lib/plexRequests'
import type { PlexWidgetsState } from './plexWidgets'

export interface PlexView {
  readonly noteGraph: Ref<NoteGraph | null>
  readonly here: Ref<string>
  readonly error: Ref<string>
  readonly nextPath: Ref<string>
  readonly isLoading: Ref<boolean>
  go(path: string): Promise<void>
  warm?(path: string): void
  readonly lifecycle: {
    followMoves(renames: readonly PathRename[]): void
    close(): void
  }
}

export interface PlexViewState {
  readonly view: PlexView
  readonly picture: ComputedRef<PlexGraph | null>
  readonly empty: ComputedRef<boolean>
  readonly dragged: ComputedRef<readonly string[]>
  readonly creatable: readonly PlexRelation[]
  readonly widgets: PlexWidgetsState
}

export interface PlexMenuState {
  readonly request: Readonly<Ref<MenuRequest | null>>
  readonly menuItems: ComputedRef<readonly MenuItem[]>
  getMenuIcon(id: string): Component | null
  /** The icon a node is drawn with, and nothing for an ordinary note. */
  getNodeIcon(node: string): Component | null
  openMenu(request: MenuRequest): void
  dismiss(reason?: 'graph' | 'explicit'): void
  chooseMenuItem(id: string): void
  /** Creates a note in the vault root and shows it. */
  makeNote(): Promise<void>
}

/** Shows the failure of an operation that runs in the background. */
export interface PlexFailureReporter {
  reportFailure(error: unknown): void
}

export interface PlexNodeActions {
  activate(node: string): void
  addNode(from: string, relation: PlexRelation, at?: { x: number; y: number }): Promise<void>
  joinNodes(from: string, to: string, relation: PlexRelation): Promise<void>
  dropNodes(dragged: readonly string[], relation: PlexRelation): Promise<void>
  openNode(node: string, showing?: PlexDestination): void
  followMoves(renamed: readonly PathRename[]): void
  getName(path: string): string
}

export interface PlexQuickLinkState {
  readonly quickLink: Ref<QuickLinkRequest | null>
  openQuickLink(request: QuickLinkRequest): void
  dismissQuickLink(): void
  dismissOutdatedQuickLink(nodeIds: ReadonlySet<string> | undefined): void
  confirmQuickLink(titleOrPath: string, isExisting: boolean): Promise<void>
  searchNotes(query: string): Promise<readonly { path: string; title: string }[]>
}

export interface PlexLinkInspectorState {
  readonly linkInspector: Ref<LinkInspectorRequest | null>
  openLinkInspector(pair: string, position: { x: number; y: number }): Promise<void>
  dismissLinkInspector(): void
  dismissOutdatedLinkInspector(): void
  saveLinkInspector(connection: NoteConnection): Promise<void>
  removeLinkInspector(): Promise<void>
}

/** What one plex tab holds. */
export interface PlexTabState {
  readonly canvas: PlexViewState
  readonly look: PlexLook
  readonly menu: PlexMenuState
  readonly nodes: PlexNodeActions
  readonly quickLink: PlexQuickLinkState
  readonly inspector: PlexLinkInspectorState
  readonly reportFailure: PlexFailureReporter['reportFailure']
  readonly pluginId?: string
}
