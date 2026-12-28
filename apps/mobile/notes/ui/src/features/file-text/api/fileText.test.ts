/** The answer to a request for a transcript, read from a core held in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { setPluginLocales } from '@numen/plugin-host'
import { asFailure } from '@numen/result'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'
import { createFileTextClients } from '@/shared/api/clients'
import { createFileTextApi } from './fileText'

const COMPUTE = 'org.example.compute'

const RECORDING = 'Talks/Spring tide.mp3'

afterEach(() => {
  setLanguage('en')
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('a transcription that failed', () => {
  it('gives the sentence of the plugin in the current language', async () => {
    setPluginLocales(
      [
        {
          id: COMPUTE,
          locales: {
            en: '{"error.busy": "{path}: the recording is already being transcribed"}',
            ru: '{"error.busy": "{path}: запись уже расшифровывается"}',
          },
        },
      ],
      { createTranslator, getLanguage },
    )
    setLanguage('ru')
    const transport = createCoreTransport({
      pluginCommands: {
        runPluginCommand: (request) => ({
          error: WIRE_ERROR_CODE.INTERNAL,
          message: 'error.busy',
          params: { path: request.path },
          pluginId: COMPUTE,
        }),
      },
    })
    const api = createFileTextApi(createFileTextClients(transport))

    const answer = await api.transcribe(RECORDING, new AbortController().signal)

    expect(answer).toStrictEqual(asFailure(`${RECORDING}: запись уже расшифровывается`))
  })
})
