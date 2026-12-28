import { getPluginText } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'

const findCoreText = (key: string): string | undefined => {
  const text = getPluginText('', key, {})
  return text === key ? undefined : text
}

/** What the connection store reports when the core refuses a change. */
export const describeFailure = (failure: {
  readonly error: string
  readonly message: string
  readonly detail?: string
}): string => {
  switch (failure.error) {
    case 'nameTaken':
      return t('connections.nameTaken')
    case 'invalidField':
      return findCoreText(failure.detail ?? '') ?? t('connections.invalidField')
    case 'providerUnavailable':
      return findCoreText(failure.detail ?? '') ?? failure.message
    case 'typeUnavailable':
      return t('connections.noSuchType')
    case 'keyStoreFailed':
      return t('connections.keyStoreFailed')
    case 'staleRevision':
      return t('connections.staleRevision')
    case 'notFound':
      return t('connections.notFound')
    default:
      return failure.message
  }
}
