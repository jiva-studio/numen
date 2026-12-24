import type { AnyTabKind, usePluginStyles } from '@numen/plugin-host'
import type { WatchVaultChanges } from '@/entities/vault'

/** What the Plex tab draws: the kinds the plugins registered, the note opened last, and how the plugins stand. */
export interface PlexTabProps {
  kinds: readonly AnyTabKind[]
  styles: Parameters<typeof usePluginStyles>[0]
  path: string | null
  shownPath?: string | null
  watch: WatchVaultChanges
  errorMessage?: string
  isLoading?: boolean
  failure?: string
}
