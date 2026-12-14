import type { PluginInfo } from './pluginInfo'
import type { PluginReport } from './report'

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

/** The result of the security audit of a plugin version. */
export type PluginAuditStatus = 'pass' | 'warn' | 'fail'

/** How serious a finding of a code audit is. */
export type PluginAuditSeverity = 'critical' | 'warning' | 'info'

/** One thing a code audit found in the code of a plugin; `line` is null where it names no line. */
export interface PluginAuditFinding {
  readonly severity: PluginAuditSeverity
  readonly rule: string
  readonly file: string
  readonly line: number | null
  readonly message: string
  readonly explanation: string
}

/**
 * One automated code audit of a version of a plugin. `auditedAt` is an ISO 8601 time, empty where
 * the registry gives none; `reviewer` is the model that read the code, empty where none is named;
 * `charsTotal` is 0 where the registry does not say how much code there is.
 */
export interface PluginAudit {
  readonly version: string
  readonly commit: string
  readonly auditedAt: string
  readonly status: PluginAuditStatus
  readonly reviewer: string
  readonly summary: string
  readonly charsRead: number
  readonly charsTotal: number
  readonly findings: readonly PluginAuditFinding[]
}

/** A plugin version the public registry revokes; the version `*` revokes every version. */
export interface PluginRevocation {
  readonly id: string
  readonly version: string
  readonly reason: string
}

/**
 * One plugin a catalog describes, as the manager lists it. `auditStatus` and `provenance` are those
 * of `version`.
 */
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
  readonly auditStatus?: PluginAuditStatus | null
}

/**
 * One plugin as the manager lists it: what the host reports of a plugin it knows, and what the
 * catalog declares of it. A plugin the catalog offers and the host does not know has no `info`.
 * The audit, the provenance and the revocation are those of `version`: the installed version where
 * the plugin is installed. `audits` are the code audits of the plugin, of any version, newest first;
 * the page that shows the plugin reads them. `isAuditUnavailable` marks audits that could not be read.
 * `report` is what the registry publishes about the plugin besides its security, which the page reads
 * too; null where it could not be read.
 * `slotPlaces` names, by the slot, the place of a slot another plugin draws.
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
  readonly auditStatus?: PluginAuditStatus | null
  readonly revocationReason?: string | null
  readonly audits?: readonly PluginAudit[]
  readonly isAuditUnavailable?: boolean
  readonly report?: PluginReport | null
  readonly slotPlaces?: Readonly<Record<string, string>>
}

/** Whether the host has the plugin on disk. */
export const isInstalled = (plugin: ManagedPlugin): boolean => plugin.info !== undefined

/** Whether the public registry revokes the version of the plugin. */
export const isRevoked = (plugin: ManagedPlugin): boolean => Boolean(plugin.revocationReason)

/** Whether the plugin is an official Jiva Studio plugin. */
export const isOfficialPlugin = (plugin: {
  readonly id: string
  readonly isOfficial?: boolean | undefined
}): boolean => plugin.isOfficial ?? plugin.id.startsWith(OFFICIAL_PLUGIN_PREFIX)

const ANY_VERSION = '*'

function findRevocationReason(
  revocations: readonly PluginRevocation[],
  id: string,
  version: string,
): string | null {
  const own = revocations.filter((one) => one.id === id)
  const found =
    own.find((one) => one.version === version) ?? own.find((one) => one.version === ANY_VERSION)
  return found?.reason ?? null
}

const EMPTY_LISTING = {
  category: '',
  feature: '',
  tabKinds: [] as readonly string[],
  isOfficial: undefined as boolean | undefined,
}

const createInstalledPlugin = (
  info: PluginInfo,
  listing: PluginListing | undefined,
  revocations: readonly PluginRevocation[],
): ManagedPlugin => {
  const from = listing ?? EMPTY_LISTING
  const sameVersion =
    listing !== undefined && listing.version === info.version ? listing : undefined
  return {
    id: info.id,
    name: info.name,
    version: info.version,
    description: info.description,
    category: from.category,
    feature: from.feature,
    tabKinds: from.tabKinds,
    isOfficial: isOfficialPlugin({ id: info.id, isOfficial: from.isOfficial }),
    provenance: sameVersion?.provenance ?? null,
    auditStatus: sameVersion?.auditStatus ?? null,
    revocationReason: findRevocationReason(revocations, info.id, info.version),
    info,
  }
}

const createAvailablePlugin = (
  listing: PluginListing,
  revocations: readonly PluginRevocation[],
): ManagedPlugin => ({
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
  revocationReason: findRevocationReason(revocations, listing.id, listing.version),
  info: undefined,
})

/**
 * The plugins the host knows, each with its catalog listing, followed by the listings that are
 * offered and not installed. Each is checked against the revoked versions at the version it has:
 * the installed one where the host knows the plugin, whatever version the catalog offers.
 */
export function createManagedPlugins(
  plugins: readonly PluginInfo[],
  listings: readonly PluginListing[],
  revocations: readonly PluginRevocation[],
): readonly ManagedPlugin[] {
  const byId = new Map(listings.map((one) => [one.id, one]))
  const installedIds = new Set(plugins.map((one) => one.id))
  const uninstalled = listings.filter((one) => one.isAvailable && !installedIds.has(one.id))
  return [
    ...plugins.map((one) => createInstalledPlugin(one, byId.get(one.id), revocations)),
    ...uninstalled.map((one) => createAvailablePlugin(one, revocations)),
  ]
}
