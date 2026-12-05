import { formatErrorMessage } from '@numen/plugin-sdk'
import { getFailureCode } from '../api/subscription'

export const isServerAway = (failure: unknown): boolean => getFailureCode(failure) === 'unavailable'

/** The text of a failure; empty for an unreachable server, which the subscription card says. */
export const getErrorMessage = (error: unknown): string =>
  isServerAway(error) ? '' : formatErrorMessage(error)
