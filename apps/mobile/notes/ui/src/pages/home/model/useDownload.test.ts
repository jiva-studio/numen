/**
 * The download of a file before it opens, through the real file client over a FileService held in memory.
 */
import { describe, expect, it, vi } from 'vitest'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createFileApi } from '@/entities/file'
import { createMobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useDownload } from './useDownload'

function createVault(answer: () => object | Promise<object>) {
  const fetched: string[] = []
  const dropped: string[] = []
  const transport = createCoreTransport({
    files: {
      fetchFile: (request) => {
        fetched.push(request.path)
        return answer()
      },
      dropDownload: (request) => {
        dropped.push(request.path)
        return answer()
      },
    },
  })
  const failures: ActionFailure[] = []
  const downloads = useDownload(
    createFileApi(createMobileClients(transport), 'test.history'),
    (failure) => failures.push(failure),
  )
  return { downloads, fetched, dropped, failures }
}

describe('useDownload', () => {
  it('downloads a file and returns true', async () => {
    const { downloads, fetched, failures } = createVault(() => ({}))

    expect(await downloads.download('Books/Guide.pdf')).toBe(true)
    expect(fetched).toStrictEqual(['Books/Guide.pdf'])
    expect(failures).toStrictEqual([])
    expect(downloads.downloading.value).toBe('')
  })

  it('says why a file was not downloaded', async () => {
    const { downloads, failures } = createVault(() => ({
      error: NOTE_ERROR_CODE.UNAVAILABLE,
      detail: 'Could not reach the sync server',
    }))

    expect(await downloads.download('Books/Guide.pdf')).toBe(false)
    expect(failures).toStrictEqual([
      { title: 'Guide.pdf not downloaded', reason: 'Could not reach the sync server' },
    ])
  })

  it('names the file being downloaded and starts no second download meanwhile', async () => {
    let finish: (answer: object) => void = () => undefined
    const { downloads, fetched } = createVault(
      () => new Promise<object>((resolve) => (finish = resolve)),
    )

    const first = downloads.download('Books/Guide.pdf')
    await Promise.resolve()
    expect(downloads.downloading.value).toBe('Books/Guide.pdf')
    expect(await downloads.download('Books/Atlas.pdf')).toBe(false)
    await vi.waitFor(() => expect(fetched).toHaveLength(1))
    finish({})
    await first

    expect(fetched).toStrictEqual(['Books/Guide.pdf'])
  })

  it('removes the download of a file', async () => {
    const { downloads, dropped, failures } = createVault(() => ({}))

    expect(await downloads.drop('Books/Guide.pdf')).toBe(true)
    expect(dropped).toStrictEqual(['Books/Guide.pdf'])
    expect(failures).toStrictEqual([])
  })

  it('says why the download of a file was not removed', async () => {
    const { downloads, failures } = createVault(() => ({
      error: NOTE_ERROR_CODE.UNAVAILABLE,
      detail: 'The file has changes that are not sent',
    }))

    expect(await downloads.drop('Books/Guide.pdf')).toBe(false)
    expect(failures).toStrictEqual([
      {
        title: 'Download of Guide.pdf not removed',
        reason: 'The file has changes that are not sent',
      },
    ])
  })
})
