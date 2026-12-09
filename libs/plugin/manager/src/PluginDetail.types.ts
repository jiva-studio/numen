import type { PluginHealth } from './pluginInfo'
import type { ContributedTab } from './tabs'
import type { ManagedPlugin, PluginAudit } from './plugins'

/**
 * The README.md of a plugin and the root the files of the plugin are served under, ending in a
 * slash: the pictures of the README are read from under it.
 */
export interface PluginReadme {
  readonly text: string
  readonly fileRoot: string
}

/**
 * What the plugin page draws; the page keeps no state of the plugin and reads it from here.
 * `isApple` draws the `mod` of a shortcut as Command. Without a README, or with an empty one, About
 * draws the description. `audits` are the code audits of the plugin, of any version, newest first.
 */
export interface PluginDetailProps {
  readonly plugin: ManagedPlugin
  readonly isEnabled: boolean
  readonly isPending?: boolean
  readonly readme?: PluginReadme | undefined
  readonly audits?: readonly PluginAudit[]
  readonly dataFileCount: number
  readonly problem: string
  readonly canInstall: boolean
  readonly hasSettings: boolean
  readonly hasSlots?: boolean
  readonly contributedTabs?: readonly ContributedTab[]
  readonly health?: readonly PluginHealth[]
  readonly isApple?: boolean
}
