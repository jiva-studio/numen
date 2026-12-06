/**
 * One plugin as the catalog knows it, in the words the window uses. The category is the one the
 * plugin declares, else the one its source gives, and empty where neither does. `isAvailable` holds
 * where a source offers the plugin and it is not installed. `auditStatus` and `provenance` are what
 * the public registry publishes about `version`, and `revocations` are the versions of the plugin it
 * revokes, `*` for every version.
 */
export interface CatalogEntry {
  readonly id: string
  readonly name: string
  readonly version: string
  readonly description: string
  readonly category: string
  readonly feature: string
  readonly tabKinds: readonly string[]
  readonly isAvailable: boolean
  readonly auditStatus?: 'pass' | 'partial' | 'warn' | 'fail' | null
  readonly provenance?: {
    readonly commit: string
    readonly commitUrl: string
    readonly runUrl?: string | null
  } | null
  readonly revocations?: readonly CatalogRevocation[]
}

/** A version of a plugin the public registry revokes, and why. */
interface CatalogRevocation {
  readonly version: string
  readonly reason: string
}

/** A source of plugins that could not be read in full. */
interface CatalogSourceFailure {
  readonly source: string
  readonly message: string
}

/** The entries of every source and the sources that could not be read in full. */
export interface CatalogListing {
  readonly entries: readonly CatalogEntry[]
  readonly sourceFailures: readonly CatalogSourceFailure[]
}
