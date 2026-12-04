import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type {
  ConnectionChange,
  ConnectionDraft,
  ConnectionInfo,
  ConnectionTypeInfo,
  OperationTitles,
  RowOption,
} from '@/entities/connection'

/**
 * The connections to services and programs, and what the rows of connections on a plugin page are
 * filled from. A value of a secret is entered once and is never read back. listRowOptions answers the
 * values a row field of the type of a connection can take, from the provider of its type, for the values
 * the row holds so far; operations are the operations the setting of rows is used for.
 */
export interface InstallationConnections {
  readonly list: Readonly<Ref<readonly ConnectionInfo[]>>
  readonly types: Readonly<Ref<readonly ConnectionTypeInfo[]>>
  readonly operationTitles: Readonly<Ref<OperationTitles>>
  /** Reads the types and the connections. */
  load(): Promise<void>
  readonly edits: ConnectionEdits
  readonly listRowOptions: (
    connectionId: string,
    field: string,
    options: Readonly<Record<string, string>>,
    operations: readonly string[],
  ) => Promise<Result<readonly RowOption[], string>>
  /** How many notes the shown vault holds. Rows of connections for embeddings say it before they index. */
  countNotes(): Promise<number>
}

/** The changes to the stored connections; each answers the connection as stored, or why it was not. */
export interface ConnectionEdits {
  readonly create: (draft: ConnectionDraft) => Promise<Result<ConnectionInfo, string>>
  readonly update: (change: ConnectionChange) => Promise<Result<ConnectionInfo, string>>
  readonly delete: (id: string) => Promise<Result<undefined, string>>
}

/** Asks the provider of a connection for the values of a row field. */
export type ListRowOptions = InstallationConnections['listRowOptions']
