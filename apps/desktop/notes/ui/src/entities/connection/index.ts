/** The connections to services and programs, and what the form of one is built from. */
export { createConnectionStore } from './model/connections'
export type { ConnectionStore } from './model/connections'
export { createConnectionApi, type ConnectionApi } from './api/connections'
export { describeFailure as describeConnectionFailure } from './lib/describeFailure'
export type {
  ConnectionChange,
  ConnectionDraft,
  ConnectionFieldInfo,
  ConnectionInfo,
  ConnectionTypeInfo,
  ConnectionValue,
  OperationTitles,
  RowOption,
  RowOptionList,
} from './lib/types'
export { CONNECTION_FIELD_TYPE } from './api/fieldTypes'
export {
  createFieldValues,
  createInitialValues,
  getEditableFields,
  getMissingFields,
  getSentFields,
  getSentSecrets,
  getStoredSecretKeys,
  isStoredKeyLost,
} from './lib/form'
export {
  getLocationText,
  getConnectionState,
  getUsedByNames,
  hasAvailableType,
  hasUnavailableConnection,
} from './lib/state'
export {
  getCompleteRows,
  getConnectionUsability,
  getRowKey,
  listDetectedRows,
  moveRow,
  readRows,
  sortByUsability,
  writeRows,
  type RowDraft,
  type StoredRow,
} from './lib/rows'
