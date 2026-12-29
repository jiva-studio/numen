/**
 * What a connection is, as the window holds it: the kinds of connection the plugins provide, the
 * connections the person made of them, and the options a row field of a connection lists. No value of
 * a secret is ever read back.
 */

/** A value a field of a connection holds. */
export type ConnectionValue = string | number | boolean

/** The type of a field of a kind of connection. */
type ConnectionFieldType = 'string' | 'number' | 'boolean' | 'enum' | 'file' | 'secret'

/**
 * One field of a kind of connection, as its form is built from it. optionsFrom is the operation of the type
 * that lists the values of a row field, empty for none.
 */
export interface ConnectionFieldInfo {
  readonly key: string
  readonly type: ConnectionFieldType
  readonly title: string
  readonly description: string
  readonly defaultValue?: ConnectionValue
  readonly fixedValue?: string
  readonly isRequired: boolean
  readonly isAddress: boolean
  readonly options: readonly { readonly value: string; readonly title: string }[]
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly optionsFrom?: string
}

/**
 * A kind of connection one plugin provides. rowFields are the values a row that names a connection of the
 * type holds besides the connection.
 */
export interface ConnectionTypeInfo {
  readonly id: string
  readonly pluginId: string
  readonly pluginName: string
  readonly title: string
  readonly description: string
  readonly operations: readonly string[]
  readonly fields: readonly ConnectionFieldInfo[]
  readonly rowFields: readonly ConnectionFieldInfo[]
  readonly isAvailable: boolean
}

/**
 * The titles the plugins give operations, by operation name; each completes "This type cannot ...".
 * An operation no plugin titles is not in it.
 */
export type OperationTitles = Readonly<Record<string, string>>

/** The kinds of connection the plugins provide, and the titles of the operations. */
export interface ConnectionTypeList {
  readonly types: readonly ConnectionTypeInfo[]
  readonly operationTitles: OperationTitles
}

/** A setting of rows of a plugin that names a connection. */
interface ConnectionUse {
  readonly pluginId: string
  readonly pluginName: string
  readonly operations: readonly string[]
}

/**
 * A connection: a stored one, or one the provider of its type detected on this machine, which is not stored and
 * cannot be changed or deleted.
 */
export interface ConnectionInfo {
  readonly id: string
  readonly typeId: string
  readonly name: string
  readonly revision: number
  readonly fields: Readonly<Record<string, ConnectionValue>>
  readonly secretKeysSet: readonly string[]
  readonly isTypeAvailable: boolean
  readonly isComplete: boolean
  readonly isDetected: boolean
  readonly path: string
  readonly uses: readonly ConnectionUse[]
}

/** A connection to create. An empty name is replaced by the title of the type. */
export interface ConnectionDraft {
  readonly typeId: string
  readonly name: string
  readonly fields: Readonly<Record<string, ConnectionValue>>
  readonly secrets: Readonly<Record<string, string>>
}

/**
 * A change of a connection. A field left out of `fields` is cleared. A secret left out of `secrets`
 * keeps its value, and an empty text clears it.
 */
export interface ConnectionChange extends Omit<ConnectionDraft, 'typeId'> {
  readonly id: string
  readonly revision: number
}

/** Why the core did not do what a call asked. */
type ConnectionErrorCode =
  | 'notFound'
  | 'nameTaken'
  | 'invalidField'
  | 'typeUnavailable'
  | 'keyStoreFailed'
  | 'staleRevision'
  | 'providerUnavailable'
  | 'failed'

/**
 * A served refusal: `message` is the text of its code, and `detail` a key of the texts of the core or a technical text.
 * `params` are the values of the parameters of `detail`; the parameter `field` is the key of the refused field.
 */
export interface ConnectionFailure {
  readonly error: ConnectionErrorCode
  readonly message: string
  readonly detail?: string
  readonly params?: Readonly<Record<string, string>>
}

/** One value a row field can take, as the provider of the connection lists it. */
export interface RowOption {
  readonly value: string
  readonly title: string
  readonly group: string
}

/** The values a row field can take. `isPartial` marks a list that misses values the provider could not read now. */
export interface RowOptionList {
  readonly options: readonly RowOption[]
  readonly isPartial: boolean
}
