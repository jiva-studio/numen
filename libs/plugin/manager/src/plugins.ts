import type { PluginInfo } from './pluginInfo'

/** The group a plugin without a category is listed under. */
export const OTHER_CATEGORY = 'other'

/** The id prefix of plugins published by Jiva Studio. */
export const OFFICIAL_PLUGIN_PREFIX = 'md.numen.'

/** Verified build provenance metadata for a plugin. */
export interface PluginProvenance {
  readonly commit: string
  readonly commitUrl: string
  readonly runUrl?: string | null
}

/** One plugin a catalog describes, as the manager lists it. */
export interface PluginListing {
  readonly id: string
  readonly name: string
  readonly version: string
  readonly description: string
  readonly category: string
  readonly feature: string
  readonly tabKinds: readonly string[]
  readonly isAvailable: boolean
  readonly isOfficial?: boolean
  readonly provenance?: PluginProvenance | null
  readonly auditStatus?: 'pass' | 'warn' | 'fail' | null
  readonly isRevoked?: boolean
}

/**
 * One plugin as the manager lists it: what the host reports of a plugin it knows, and what the
 * catalog declares of it. A plugin the catalog offers and the host does not know has no `info`.
 */
export interface ManagedPlugin {
  readonly id: string
  readonly name: string
  readonly version: string
  readonly description: string
  readonly category: string
  readonly feature: string
  readonly tabKinds: readonly string[]
  readonly info: PluginInfo | undefined
  readonly isOfficial?: boolean
  readonly provenance?: PluginProvenance | null
  readonly auditStatus?: 'pass' | 'warn' | 'fail' | null
  readonly isRevoked?: boolean
}

/** Whether the host has the plugin on disk. */
export const isInstalled = (plugin: ManagedPlugin): boolean => plugin.info !== undefined

/** Whether the plugin is an official Jiva Studio plugin. */
export const isOfficialPlugin = (plugin: {
  readonly id: string
  readonly isOfficial?: boolean | undefined
}): boolean => plugin.isOfficial ?? plugin.id.startsWith(OFFICIAL_PLUGIN_PREFIX)

const EMPTY_LISTING = {
  category: '',
  feature: '',
  tabKinds: [] as readonly string[],
  isOfficial: undefined as boolean | undefined,
  provenance: null as PluginProvenance | null,
  auditStatus: null as 'pass' | 'warn' | 'fail' | null,
  isRevoked: false,
}

const createInstalledPlugin = (
  info: PluginInfo,
  listing: PluginListing | undefined,
): ManagedPlugin => {
  const from = listing ?? EMPTY_LISTING
  const matchesVersion = listing !== undefined && listing.version === info.version
  return {
    id: info.id,
    name: info.name,
    version: info.version,
    description: info.description,
    category: from.category,
    feature: from.feature,
    tabKinds: from.tabKinds,
    isOfficial: isOfficialPlugin({ id: info.id, isOfficial: from.isOfficial }),
    provenance: matchesVersion ? (from.provenance ?? null) : null,
    auditStatus: matchesVersion ? (from.auditStatus ?? null) : null,
    isRevoked: matchesVersion ? Boolean(from.isRevoked) : false,
    info,
  }
}

const createAvailablePlugin = (listing: PluginListing): ManagedPlugin => ({
  id: listing.id,
  name: listing.name,
  version: listing.version,
  description: listing.description,
  category: listing.category,
  feature: listing.feature,
  tabKinds: listing.tabKinds,
  isOfficial: isOfficialPlugin(listing),
  provenance: listing.provenance ?? null,
  auditStatus: listing.auditStatus ?? null,
  isRevoked: Boolean(listing.isRevoked),
  info: undefined,
})

/**
 * The plugins the host knows, each with its catalog listing, followed by the listings that are
 * offered and not installed.
 */
export function createManagedPlugins(
  plugins: readonly PluginInfo[],
  listings: readonly PluginListing[],
): readonly ManagedPlugin[] {
  const byId = new Map(listings.map((one) => [one.id, one]))
  const installedIds = new Set(plugins.map((one) => one.id))
  const uninstalled = listings.filter((one) => one.isAvailable && !installedIds.has(one.id))
  return [
    ...plugins.map((one) => createInstalledPlugin(one, byId.get(one.id))),
    ...uninstalled.map(createAvailablePlugin),
  ]
}
