/**
 * The download calls of the file service, as a failed download is worded for the person.
 */
import { describe, expect, it } from 'vitest'
import { UNMET_REQUIREMENT_HEADER } from '@numen/core-client'
import { formatError } from '@/shared/api/errors'
import { createDownloadApi } from './downloads'

const createRefusal = (message: string, requirement?: string) =>
  Object.assign(new Error(message), {
    name: 'ConnectError',
    code: 9,
    rawMessage: message,
    metadata: new Headers(requirement ? { [UNMET_REQUIREMENT_HEADER]: requirement } : {}),
  })

const failDownload = async (failure: Error): Promise<unknown> => {
  const api = createDownloadApi({
    fetchFile: () => Promise.reject(failure),
  } as never)
  return api.fetchFile('Videos/Lecture.mp4').catch((error: unknown) => error)
}

describe('a download that fails', () => {
  it('says Numen Sync needs an identity where the core names the missing identity', async () => {
    const failure = await failDownload(
      createRefusal('plugin md.numen.tools.sync is not started: it requires identity', 'identity'),
    )

    expect(formatError(failure)).toBe('Numen Sync needs an identity to download this file.')
  })

  it('states the reason the core gives where no requirement is unmet', async () => {
    const failure = await failDownload(
      createRefusal('This file is not on the sync server for this vault.'),
    )

    expect(formatError(failure)).toBe('This file is not on the sync server for this vault.')
  })
})
