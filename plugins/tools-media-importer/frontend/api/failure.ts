import type { ApiError } from '@numen/plugin-sdk'
import { t } from '../lib/t'
import { ErrorCode } from './importer'

/** The message displayed to the user for a method failure. */
export const describeError = (error: ApiError): string => {
  switch (error.code) {
    case ErrorCode.notFound:
      return t('error.notALink')
    case ErrorCode.failedPrecondition:
      return t('error.noVault')
    default:
      return t('error.unreadable')
  }
}
