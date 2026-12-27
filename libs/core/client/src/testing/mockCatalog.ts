import { create } from '@bufbuild/protobuf'
import {
  CatalogEntrySchema,
  ManifestContributesSchema,
  ManifestTabKindSchema,
} from '@numen/protocol'
import {
  CATALOG_STATE,
  type CatalogEntry,
  type CatalogIncompatibilityValue,
  type CatalogStateValue,
} from '../catalog'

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
    contributes: createMockContributes(options),
  })
}
