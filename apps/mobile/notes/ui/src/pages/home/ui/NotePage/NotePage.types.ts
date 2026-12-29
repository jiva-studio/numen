import type { AnyTabKind, SlotHost, usePluginStyles } from '@numen/plugin-host'
import type { VaultFile } from '@/entities/file'
import type { NoteEditor } from '@/features/note-editor'

/**
 * The tab kinds the plugins registered, their stylesheets and slots, the tab one of them asked to open last, and how
 * far the start of the plugins is.
 */
export interface StartedPlugins {
  readonly kinds: readonly AnyTabKind[]
  readonly styles: Parameters<typeof usePluginStyles>[0]
  readonly isLoading: boolean
  readonly failure: string
  readonly slots?: SlotHost
  readonly requestedTab?: { readonly tab: string } | null
}

/** The note a page shows, the plugins that draw it, and the height of the foot of the screen in pixels. */
export interface NotePageProps {
  readonly file: VaultFile
  readonly vaultName: string
  readonly files: readonly VaultFile[]
  readonly editor: NoteEditor
  readonly isEditing: boolean
  readonly plugins: StartedPlugins
  readonly footHeight: number
}
