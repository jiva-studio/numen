/**
 * The download calls of the file service, as a failed download is worded for the person.
 */
import { describe, expect, it } from 'vitest'
import { ErrorCode } from '@numen/protocol'
import { formatError } from '@/shared/api/errors'
import { createDownloadApi } from './downloads'

const failDownload = async (detail: string, unmetRequirement = ''): Promise<unknown> => {
  const api = createDownloadApi({
    fetchFile: () =>
      Promise.resolve({
        error: ErrorCode.UNAVAILABLE,
        detail,
        unmetRequirement,
      }),
  } as never)
  return api.fetchFile('Videos/Lecture.mp4').catch((error: unknown) => error)
}

describe('a download that fails', () => {
  it('says Numen Sync needs an identity where the core names the missing identity', async () => {
    const failure = await failDownload(
      'plugin md.numen.tools.sync is not started: it requires identity',
      'identity',
    )

    expect(formatError(failure)).toBe('Numen Sync needs an identity to download this file.')
  })

  it('states the reason the core gives where no requirement is unmet', async () => {
    const failure = await failDownload('This file is not on the sync server for this vault.')

    expect(formatError(failure)).toBe('This file is not on the sync server for this vault.')
  })
})
