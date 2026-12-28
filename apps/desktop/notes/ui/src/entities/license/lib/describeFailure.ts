import { t } from '@/shared/lib/t'
import type { LicenseFailure } from './types'

/** What the license store reports when the core refuses an activation or deactivation. */
export const describeFailure = (failure: LicenseFailure): string => {
  switch (failure.error) {
    case 'invalidKey':
      return t('licenses.invalidKey')
    case 'activationLimitReached':
      return t('licenses.limitReached')
    case 'expired':
      return t('licenses.expired')
    case 'disabled':
      return t('licenses.disabled')
    case 'productMismatch':
      return t('licenses.productMismatch')
    case 'providerUnavailable':
      return failure.message === '' ? t('licenses.serverUnavailable') : failure.message
    case 'keyStoreFailed':
      return t('licenses.keyStoreFailed')
    case 'notFound':
      return t('licenses.notFound')
    default:
      return failure.message
  }
}
