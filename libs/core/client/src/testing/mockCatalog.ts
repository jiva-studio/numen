import { create } from '@bufbuild/protobuf'
import {
  CatalogEntrySchema,
  ManifestContributesSchema,
  ManifestTabKindSchema,
} from '@numen/protocol'
import { asFailure, asValue } from '@numen/result'
import {
  CATALOG_STATE,
  type CatalogEntry,
  type CatalogIncompatibilityValue,
  type CatalogStateValue,
  type PluginCatalog,
} from '../catalog'

/** A code audit a catalog entry made for a test carries, as the wire carries it. */
export interface MockCatalogAudit {
  readonly version: string
  readonly commit: string
  readonly auditedAt: string
  readonly status: string
  readonly reviewer: string
  readonly summary: string
  readonly charsRead: bigint
  readonly charsTotal: bigint
  readonly findings: readonly {
    readonly severity: string
    readonly rule: string
    readonly file: string
    readonly line: number
    readonly message: string
    readonly explanation: string
  }[]
}

/** What a catalog entry made for a test is given. */
export interface MockCatalogEntryOptions {
  readonly name?: string
  readonly version?: string
  readonly description?: string
  readonly category?: string
  readonly feature?: string
  readonly state?: CatalogStateValue
  readonly incompatibility?: CatalogIncompatibilityValue
  readonly incompatibilityDetail?: string
  readonly auditStatus?: string
  readonly provenance?: {
    readonly commit: string
    readonly commitUrl: string
    readonly runUrl: string
  }
  readonly audits?: readonly MockCatalogAudit[]
  readonly tabKinds?: readonly (string | { readonly kind: string; readonly title: string })[]
}

function createMockContributes(options: MockCatalogEntryOptions) {
  return create(ManifestContributesSchema, {
    feature: options.feature ?? '',
    category: options.category ?? '',
    tabKinds: (options.tabKinds ?? []).map((one) =>
      create(ManifestTabKindSchema, typeof one === 'string' ? { kind: one } : one),
    ),
  })
}

function createMockIncompatibility(options: MockCatalogEntryOptions) {
  if (options.incompatibility === undefined) return {}
  return {
    incompatibility: options.incompatibility,
    incompatibilityDetail: options.incompatibilityDetail ?? '',
  }
}

/** A catalog entry for the plugin `id`, installed unless the options say otherwise. */
export function createMockCatalogEntry(
  id: string,
  options: MockCatalogEntryOptions = {},
): CatalogEntry {
  return create(CatalogEntrySchema, {
    id,
    name: options.name ?? id,
    version: options.version ?? '1.0.0',
    description: options.description ?? '',
    category: options.category ?? '',
    source: 'mock',
    state: options.state ?? CATALOG_STATE.INSTALLED,
    ...createMockIncompatibility(options),
    auditStatus: options.auditStatus ?? '',
    ...(options.provenance === undefined ? {} : { provenance: options.provenance }),
    audits: (options.audits ?? []).map((audit) => ({ ...audit, findings: [...audit.findings] })),
    contributes: createMockContributes(options),
  })
}

/** A PluginCatalog over a list of entries that a test changes through `setEntries`. */
export interface MockPluginCatalog extends PluginCatalog {
  setEntries(entries: readonly CatalogEntry[]): void
  /** The kinds of tab lookups for, in order. */
  getAskedKinds(): readonly string[]
}

export function createMockPluginCatalog(initial: readonly CatalogEntry[] = []): MockPluginCatalog {
  let entries = initial
  const lookups: string[] = []
  return {
    setEntries: (next) => {
      entries = next
    },
    getAskedKinds: () => lookups,
    list: () => Promise.resolve(asValue({ entries, revocations: [], sourceErrors: [] })),
    get: (id) => {
      const entry = entries.find((one) => one.id === id)
      return Promise.resolve(
        entry
          ? asValue({ entry, sourceErrors: [] })
          : asFailure({ error: 'notFound', message: 'not found', sourceErrors: [] }),
      )
    },
    findByTabKind: (kind) => {
      lookups.push(kind)
      const entry = entries.find((one) =>
        one.contributes?.tabKinds.some((tabKind) => tabKind.kind === kind),
      )
      return Promise.resolve(
        entry
          ? asValue({ entry, sourceErrors: [] })
          : asFailure({ error: 'notFound', message: 'not found', sourceErrors: [] }),
      )
    },
    getReadme: () => Promise.resolve(asValue('')),
  }
}
