import { Code, ConnectError } from '@connectrpc/connect'
import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  DropDownloadResponseSchema,
  ErrorCode,
  FetchFileResponseSchema,
  GetDownloadProgressResponseSchema,
} from '@numen/protocol'
import { createFileRpc } from '../clients'
import { createCoreTransport } from '../testing/router'
import { createDownloadClient, type DownloadRpc } from './downloads'

const NO_DOWNLOADS: DownloadRpc = {
  fetchFile: () => Promise.resolve(create(FetchFileResponseSchema)),
  dropDownload: () => Promise.resolve(create(DropDownloadResponseSchema)),
  getDownloadProgress: () => Promise.resolve(create(GetDownloadProgressResponseSchema)),
}

describe('getDownloadProgress', () => {
  it('returns the bytes done and the size of the file for the requested path', async () => {
    const asked: string[] = []
    const client = createDownloadClient({
      ...NO_DOWNLOADS,
      getDownloadProgress: (request) => {
        asked.push(request.path ?? '')
        return Promise.resolve(
          create(GetDownloadProgressResponseSchema, {
            isKnown: true,
            bytesDone: 3n,
            bytesTotal: 9n,
          }),
        )
      },
    })

    const result = await client.getDownloadProgress('Books/Guide.pdf')

    expect(asked).toStrictEqual(['Books/Guide.pdf'])
    expect(result).toStrictEqual({
      ok: true,
      value: { isKnown: true, bytesDone: 3, bytesTotal: 9 },
    })
  })

  it('returns not known when the core says no download runs', async () => {
    const client = createDownloadClient(NO_DOWNLOADS)

    const result = await client.getDownloadProgress('a.pdf')

    expect(result).toStrictEqual({
      ok: true,
      value: { isKnown: false, bytesDone: 0, bytesTotal: 0 },
    })
  })

  it('returns the text of the code of a failed call', async () => {
    const client = createDownloadClient({
      ...NO_DOWNLOADS,
      getDownloadProgress: () =>
        Promise.reject(new ConnectError('No vault is open', Code.FailedPrecondition)),
    })

    const result = await client.getDownloadProgress('a.pdf')

    expect(result).toStrictEqual({ ok: false, error: 'not possible right now' })
  })

  it('hides raw transport text on an internal failure', async () => {
    const client = createDownloadClient({
      ...NO_DOWNLOADS,
      getDownloadProgress: () =>
        Promise.reject(new ConnectError('sql: database is closed', Code.Internal)),
    })

    const result = await client.getDownloadProgress('a.pdf')

    expect(result).toStrictEqual({ ok: false, error: 'internal error' })
  })
})

describe('fetchFile and dropDownload', () => {
  it('reads the unmet requirement from a FetchFile error response', async () => {
    const files = createFileRpc(
      createCoreTransport({
        files: {
          fetchFile: () =>
            create(FetchFileResponseSchema, {
              error: ErrorCode.UNAVAILABLE,
              detail: 'plugin md.numen.sync is not started: it requires identity',
              unmetRequirement: 'identity',
            }),
        },
      }),
    )

    const result = await createDownloadClient(files).fetchFile('a.pdf')

    expect(result).toStrictEqual({
      ok: false,
      error: {
        message: 'service unavailable',
        reason: { text: 'plugin md.numen.sync is not started: it requires identity', params: {} },
        unmetRequirement: 'identity',
      },
    })
  })

  it('reads a DropDownload error response as the text of its code and the reason', async () => {
    const client = createDownloadClient({
      ...NO_DOWNLOADS,
      dropDownload: () =>
        Promise.resolve(
          create(DropDownloadResponseSchema, {
            error: ErrorCode.UNAVAILABLE,
            detail: 'error.changed',
            params: { name: 'a.pdf' },
          }),
        ),
    })

    const result = await client.dropDownload('a.pdf')

    expect(result).toStrictEqual({
      ok: false,
      error: {
        message: 'service unavailable',
        reason: { text: 'error.changed', params: { name: 'a.pdf' } },
        unmetRequirement: '',
      },
    })
  })

  it('returns ok when FetchFile succeeds', async () => {
    const client = createDownloadClient(NO_DOWNLOADS)

    expect(await client.fetchFile('a.pdf')).toStrictEqual({ ok: true, value: null })
  })

  it('formats transport failures without an unmet requirement', async () => {
    const client = createDownloadClient({
      ...NO_DOWNLOADS,
      fetchFile: () =>
        Promise.reject(new ConnectError('The download was interrupted. Try again.', Code.Unavailable)),
    })

    expect(await client.fetchFile('a.pdf')).toStrictEqual({
      ok: false,
      error: {
        message: 'Numen is busy; try again',
        unmetRequirement: '',
      },
    })
  })
})
