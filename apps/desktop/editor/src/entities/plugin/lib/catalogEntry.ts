/**
 * One plugin as the catalog knows it, in the words the window uses. The category is the one the
 * plugin declares, else the one its source gives, and empty where neither does. `isAvailable` holds
 * where a source offers the plugin and it is not installed. `auditStatus` and `provenance` are what
 * the public registry publishes about `version`, `audits` are the code audits of the plugin it
 * publishes, of any version, newest first, and `revocations` are the versions of the plugin it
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
  readonly auditStatus?: 'pass' | 'warn' | 'fail' | null
  readonly provenance?: {
    readonly commit: string
    readonly commitUrl: string
    readonly runUrl?: string | null
  } | null
  readonly audits?: readonly CatalogAudit[]
  readonly revocations?: readonly CatalogRevocation[]
}

/** One thing a code audit found in the code of a plugin; `line` is null where it names no line. */
interface CatalogAuditFinding {
  readonly severity: 'critical' | 'warning' | 'info'
  readonly rule: string
  readonly file: string
  readonly line: number | null
  readonly message: string
  readonly explanation: string
}

/**
 * One automated code audit of a version of a plugin. `auditedAt` is an ISO 8601 time, empty where
 * the registry gives none; `reviewer` is empty where it names none; `charsTotal` is 0 where it does
 * not say how much code there is.
 */
interface CatalogAudit {
  readonly version: string
  readonly commit: string
  readonly auditedAt: string
  readonly status: 'pass' | 'warn' | 'fail'
  readonly reviewer: string
  readonly summary: string
  readonly charsRead: number
  readonly charsTotal: number
  readonly findings: readonly CatalogAuditFinding[]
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
