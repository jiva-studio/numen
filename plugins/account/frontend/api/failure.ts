/** The code carried by a failed backend call, or empty when the error carries none. */
export const getFailureCode = (failure: unknown): string =>
  failure instanceof Error && 'code' in failure ? String(failure.code) : ''

export const isServerAway = (failure: unknown): boolean => getFailureCode(failure) === 'unavailable'
