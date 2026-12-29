import type { DownloadFailure } from '@numen/core-client'
import { getProviderText } from '@numen/plugin-host'

/** The capability of the plugin that keeps the bytes of the absent files. */
const FILES_PROVIDER = 'files.provider'

/** The reason of the plugin that keeps the file, else the text of the code. */
export const describeDownloadFailure = ({ message, reason }: DownloadFailure): string =>
  (reason && getProviderText(FILES_PROVIDER, reason.text, reason.params)) || message
