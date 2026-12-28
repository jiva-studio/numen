import { t } from '@/shared/lib/t'

const toUpperFirst = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

/** What the connection store reports when the core refuses a change. */
export const describeFailure = (failure: {
  readonly error: string
  readonly message: string
}): string => {
  switch (failure.error) {
    case 'nameTaken':
      return t('connections.nameTaken')
    case 'invalidField':
      return failure.message === ''
        ? t('connections.invalidField')
        : `${toUpperFirst(failure.message)}.`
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
