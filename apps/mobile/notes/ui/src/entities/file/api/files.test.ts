/**
 * What the file calls send to the core and what they make of its answers. The core's side of the
 * wire is a stand-in for `fetch`, which answers in the protocol's JSON encoding.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createBearerTransport } from '@numen/core-client'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { createMobileClients } from '@/shared/api/clients'
import { createFileApi } from './files'

interface FileCall {
  readonly url: string
  readonly authorization: string | null
  readonly body: unknown
}

function answerFileService(status: number, answer: object) {
  const calls: FileCall[] = []
  vi.stubGlobal('fetch', async (input: unknown, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    calls.push({
      url: request.url,
      authorization: request.headers.get('Authorization'),
      body: await request.json(),
    })
    return new Response(JSON.stringify(answer), {
      status,
      headers: { 'content-type': 'application/json' },
    })
  })
  const clients = createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken'))
  return { api: createFileApi(clients, 'test.history'), calls }
}

afterEach(() => {
  vi.unstubAllGlobals()
  setPluginLocales([], createTranslator)
})

describe('createFileApi.fetchFile and dropDownload', () => {
  it('calls FetchFile with bearer auth', async () => {
    const { api, calls } = answerFileService(200, {})

    const answer = await api.fetchFile('Books/Guide.pdf')

    expect(answer).toStrictEqual({ ok: true, value: null })
    expect(calls).toStrictEqual([
      {
        url: 'http://127.0.0.1:1/numen.v1.FileService/FetchFile',
        authorization: 'Bearer t0ken',
        body: { path: 'Books/Guide.pdf' },
      },
    ])
  })

  it('calls DropDownload with the file path', async () => {
    const { api, calls } = answerFileService(200, {})

    const answer = await api.dropDownload('Books/Guide.pdf')

    expect(answer).toStrictEqual({ ok: true, value: null })
    expect(calls.map((call) => call.url)).toStrictEqual([
      'http://127.0.0.1:1/numen.v1.FileService/DropDownload',
    ])
    expect(calls[0]?.body).toStrictEqual({ path: 'Books/Guide.pdf' })
  })

  it('returns the sentence of the provider for a DropDownload error code response', async () => {
    setPluginLocales(
      [
        {
          id: 'org.example.cloud',
          capabilities: ['files.provider'],
          locales: { en: '{"error.changed":"{name} has changes that are not sent"}' },
        },
      ],
      createTranslator,
    )
    const { api } = answerFileService(200, {
      error: 'ERROR_CODE_UNAVAILABLE',
      detail: 'error.changed',
      params: { name: 'Guide.pdf' },
    })

    const answer = await api.dropDownload('Books/Guide.pdf')

    expect(answer).toStrictEqual({ ok: false, error: 'Guide.pdf has changes that are not sent' })
  })

  it('returns the text of the code when no provider plugin is installed', async () => {
    const { api } = answerFileService(200, {
      error: 'ERROR_CODE_UNAVAILABLE',
      detail: 'the plugin for files.provider is not installed',
    })

    const answer = await api.fetchFile('Books/Guide.pdf')

    expect(answer).toStrictEqual({
      ok: false,
      error: 'service unavailable',
    })
  })

  it('says that a download was interrupted', async () => {
    const { api } = answerFileService(503, {
      code: 'unavailable',
      message: 'The download was interrupted. Try again.',
    })

    expect(await api.fetchFile('Books/Guide.pdf')).toStrictEqual({
      ok: false,
      error: 'the download was interrupted, try again',
    })
  })

  it('formats non-carried internal errors without leaking raw details', async () => {
    const { api } = answerFileService(500, {
      code: 'internal',
      message: 'open /data/user/0/vault/Books/Guide.pdf: permission denied',
    })

    const answer = await api.fetchFile('Books/Guide.pdf')

    expect(answer).toStrictEqual({
      ok: false,
      error: 'Numen had an internal error',
    })
    expect(answer.ok ? '' : answer.error).not.toContain('permission denied')
  })
})
