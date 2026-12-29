/**
 * The download calls of the file service, as a failed download is worded for the person.
 */
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { afterEach, describe, expect, it } from 'vitest'
import { formatError } from '@/shared/api/errors'
import { createDownloadApi } from './downloads'

const ERROR_CODE_UNAVAILABLE = 17

const failDownload = async (detail: string, unmetRequirement = ''): Promise<unknown> => {
  const api = createDownloadApi({
    fetchFile: () =>
      Promise.resolve({
        error: ERROR_CODE_UNAVAILABLE,
        detail,
        unmetRequirement,
      }),
  } as never)
  return api.fetchFile('Videos/Lecture.mp4').catch((error: unknown) => error)
}

afterEach(() => setPluginLocales([], createTranslator))

describe('a download that fails', () => {
  it('says Numen Sync needs an identity where the core names the missing identity', async () => {
    const failure = await failDownload(
      'plugin md.numen.sync is not started: it requires identity',
      'identity',
    )

    expect(formatError(failure)).toBe('Numen Sync needs an identity to download this file.')
  })

  it('states the sentence of the plugin that provides the files', async () => {
    setPluginLocales(
      [
        {
          id: 'org.example.cloud',
          capabilities: ['files.provider'],
          locales: { en: '{"error.noPlan":"Choose a plan to download this file."}' },
        },
      ],
      createTranslator,
    )

    const failure = await failDownload('error.noPlan')

    expect(formatError(failure)).toBe('Choose a plan to download this file.')
  })

  it('states the text of the code where the reason is no key of a provider', async () => {
    const failure = await failDownload('the plugin for files.provider is not installed')

    expect(formatError(failure)).toBe('service unavailable')
  })
})
