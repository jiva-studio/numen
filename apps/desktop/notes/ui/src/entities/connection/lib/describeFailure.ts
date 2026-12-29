import { getPluginText } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'
import type { ConnectionFailure, ConnectionTypeInfo } from './types'

const TEXT_KEYS: Readonly<Partial<Record<string, Parameters<typeof t>[0]>>> = {
  nameTaken: 'connections.nameTaken',
  invalidField: 'connections.invalidField',
  typeUnavailable: 'connections.noSuchType',
  keyStoreFailed: 'connections.keyStoreFailed',
  staleRevision: 'connections.staleRevision',
  notFound: 'connections.notFound',
}

const nameField = (
  params: Readonly<Record<string, string>>,
  type: ConnectionTypeInfo | undefined,
): Readonly<Record<string, string>> => {
  const title = type?.fields.find((one) => one.key === params['field'])?.title
  return title ? { ...params, field: title } : params
}

/**
 * What the connection store reports when the core refuses a change: the text of the key in `detail`, else of the error.
 * A refused field is named by its title in `type`.
 */
export const describeFailure = (
  { error, message, detail = '', params = {} }: ConnectionFailure,
  type?: ConnectionTypeInfo,
): string => {
  const reason = getPluginText('', detail, nameField(params, type))
  if (reason !== detail) return reason
  const key = TEXT_KEYS[error]
  return key ? t(key) : message
}
