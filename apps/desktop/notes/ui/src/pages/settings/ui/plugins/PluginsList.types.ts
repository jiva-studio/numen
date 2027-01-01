import type { PluginHealth } from '@numen/plugin-manager'
import type { InstallationSettings } from '@/features/plugin-settings'
import type { CatalogEntry } from '@/entities/plugin'
import type { PluginInfo } from '@/entities/settings'

export interface PluginsListProps {
  settings: Pick<InstallationSettings, 'getSetting' | 'write'>
  catalog: readonly CatalogEntry[]
  query: string
  plugins: readonly PluginInfo[]
  hasShortcuts?: boolean
  health?: Readonly<Record<string, readonly PluginHealth[]>>
  paidProducts?: readonly string[]
}
