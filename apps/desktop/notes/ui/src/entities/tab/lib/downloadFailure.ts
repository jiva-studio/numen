import { isGenericMessage } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'

/** The kind of the tab that stands for a file while its bytes are brought. */
export const DOWNLOAD_KIND = 'download'

/** The sentence a failed download is shown as: the reason the core states, else a generic sentence. */
export const formatDownloadFailure = (error: unknown): string => {
  const text = formatError(error)
  return text === '' || isGenericMessage(text) ? t('tabs.downloadFailed') : text
}
