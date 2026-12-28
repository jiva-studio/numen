import { getPluginText } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'

const TEXT_KEYS: Readonly<Partial<Record<string, Parameters<typeof t>[0]>>> = {
  nameTaken: 'connections.nameTaken',
  invalidField: 'connections.invalidField',
  typeUnavailable: 'connections.noSuchType',
  keyStoreFailed: 'connections.keyStoreFailed',
  staleRevision: 'connections.staleRevision',
  notFound: 'connections.notFound',
}

/** What the connection store reports when the core refuses a change: the text of the key in `detail`, else of the error. */
export const describeFailure = ({
  error,
  message,
  detail = '',
}: {
  readonly error: string
  readonly message: string
  readonly detail?: string
}): string => {
  const reason = getPluginText('', detail, {})
  if (reason !== detail) return reason
  const key = TEXT_KEYS[error]
  return key ? t(key) : message
}
