import { getUnmetRequirement } from '@numen/core-client'
import { formatError } from '@/shared/api/errors'
import { WORDS } from '../words'

/** The kind of the tab that stands for a file while its bytes are brought. */
export const DOWNLOAD_KIND = 'download'

/** The condition the core names when the sync plugin does not start because the device has no identity. */
const IDENTITY_REQUIREMENT = 'identity'

const GENERIC_FAILURES: ReadonlySet<string> = new Set([
  formatError(undefined),
  'internal error',
  'request timed out',
])

/** The sentence a failed download is shown as: the reason the core states, else a generic sentence. */
export const formatDownloadFailure = (error: unknown): string => {
  if (getUnmetRequirement(error) === IDENTITY_REQUIREMENT) return WORDS.downloadNeedsIdentity
  const text = formatError(error)
  return GENERIC_FAILURES.has(text) || text === '' ? WORDS.downloadFailed : text
}
