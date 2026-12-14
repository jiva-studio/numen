/**
 * The plugin catalog: the plugins the application has, the ones it could have, and the plugin that
 * provides a kind of tab. Entries are the generated protocol types.
 */
import { create } from '@bufbuild/protobuf'
import type { Client } from '@connectrpc/connect'
import {
  ErrorCode,
  CatalogIncompatibility,
  type CatalogService,
  CatalogState,
  type CatalogEntry as CatalogEntryMessage,
  type CatalogSourceError as CatalogSourceErrorMessage,
  type CatalogRevocation as CatalogRevocationMessage,
  type CatalogAudit as CatalogAuditMessage,
  type CatalogReport as CatalogReportMessage,
  CatalogReportSchema,
} from '@numen/protocol'
import {
  asFailure,
  asValue,
  formatErrorCodeMessage,
  formatErrorMessage,
  type Failure,
  type Result,
} from '@numen/result'

/** One plugin as the catalog knows it. */
export type CatalogEntry = CatalogEntryMessage
/** A source that could not be read in full. */
export type CatalogSourceError = CatalogSourceErrorMessage
/** A plugin version the public registry revokes; the version `*` revokes every version. */
type CatalogRevocation = CatalogRevocationMessage
/** One code audit of a plugin version that the public registry publishes. */
export type CatalogAudit = CatalogAuditMessage
/** What the public registry publishes about a plugin besides its security. */
export type CatalogReport = CatalogReportMessage

export const CATALOG_STATE = CatalogState
export type CatalogStateValue = CatalogState

export const CATALOG_INCOMPATIBILITY = CatalogIncompatibility
export type CatalogIncompatibilityValue = CatalogIncompatibility

/** The calls of CatalogService the catalog is read through. */
export type CatalogClient = Pick<
  Client<typeof CatalogService>,
  | 'listCatalog'
  | 'getCatalogEntry'
  | 'findCatalogEntryByTabKind'
  | 'getCatalogReadme'
  | 'listCatalogAudits'
  | 'getCatalogReport'
>

/**
 * The entries of every source, the plugin versions the public registry revokes and the sources that
 * could not be read in full.
 */
export interface CatalogListing {
  readonly entries: readonly CatalogEntry[]
  readonly revocations: readonly CatalogRevocation[]
  readonly sourceErrors: readonly CatalogSourceError[]
}

/** An entry that was found, and the sources that failed while it was looked for. */
export interface CatalogMatch {
  readonly entry: CatalogEntry
  readonly sourceErrors: readonly CatalogSourceError[]
}

/** Why no entry was returned: the catalog has none, or the call failed. */
export type CatalogFailure =
  | (Failure<'notFound'> & { readonly sourceErrors: readonly CatalogSourceError[] })
  | Failure<'unavailable'>

/** The plugin catalog of the application. */
export interface PluginCatalog {
  list(): Promise<Result<CatalogListing, CatalogFailure>>
  get(id: string): Promise<Result<CatalogMatch, CatalogFailure>>
  findByTabKind(kind: string): Promise<Result<CatalogMatch, CatalogFailure>>
  /** The README.md of an installed plugin, enabled or not; empty where the plugin has none. */
  getReadme(id: string): Promise<Result<string, CatalogFailure>>
  /** The code audits of a plugin, of any version, newest first; none where no source lists it. */
  listAudits(id: string): Promise<Result<readonly CatalogAudit[], CatalogFailure>>
  /** What the public registry publishes about a plugin besides its security; empty where it publishes nothing. */
  getReport(id: string): Promise<Result<CatalogReport, CatalogFailure>>
}

interface EntryAnswer {
  readonly error: ErrorCode
  readonly entry?: CatalogEntry | undefined
  readonly sourceErrors: CatalogSourceError[]
}

const readMatch = (answer: EntryAnswer): Result<CatalogMatch, CatalogFailure> => {
  if (answer.error === ErrorCode.NOT_FOUND) {
    return asFailure({
      error: 'notFound',
      message: 'not found',
      sourceErrors: answer.sourceErrors,
    })
  }
  if (answer.error !== ErrorCode.UNSPECIFIED) {
    return asFailure({
      error: 'unavailable',
      message: formatErrorCodeMessage(answer.error),
    })
  }
  if (answer.entry === undefined) {
    return asFailure({
      error: 'notFound',
      message: 'not found',
      sourceErrors: answer.sourceErrors,
    })
  }
  return asValue({ entry: answer.entry, sourceErrors: answer.sourceErrors })
}

const readUnavailableFailure = (error: unknown): Result<never, CatalogFailure> =>
  asFailure({ error: 'unavailable', message: formatErrorMessage(error) })

/** The catalog read through a CatalogService client. */
export const createPluginCatalog = (client: CatalogClient): PluginCatalog => ({
  list: async () => {
    try {
      const answer = await client.listCatalog({})
      return asValue({
        entries: answer.entries,
        revocations: answer.revocations,
        sourceErrors: answer.sourceErrors,
      })
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
  get: async (id) => {
    try {
      return readMatch(await client.getCatalogEntry({ id }))
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
  findByTabKind: async (kind) => {
    try {
      return readMatch(await client.findCatalogEntryByTabKind({ kind }))
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
  getReadme: async (id) => {
    try {
      return asValue((await client.getCatalogReadme({ id })).text)
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
  listAudits: async (id) => {
    try {
      const audits: CatalogAudit[] = []
      let pageToken = ''
      do {
        const page = await client.listCatalogAudits({ id, pageToken })
        audits.push(...page.audits)
        pageToken = page.nextPageToken
      } while (pageToken !== '')
      return asValue(audits)
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
  getReport: async (id) => {
    try {
      return asValue((await client.getCatalogReport({ id })).report ?? create(CatalogReportSchema))
    } catch (error) {
      return readUnavailableFailure(error)
    }
  },
})
