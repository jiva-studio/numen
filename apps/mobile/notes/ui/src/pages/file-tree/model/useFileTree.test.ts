import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { FileApi, FileRow } from '@/entities/file'
import { useFileTree } from './useFileTree'

const guide: FileRow = {
  path: 'Books/Guide.pdf',
  name: 'Guide.pdf',
  isFolder: false,
  isAbsent: true,
}

const list: FileRow = {
  path: 'Shopping list.md',
  name: 'Shopping list.md',
  isFolder: false,
  isAbsent: false,
}

function createFilesStub(rows: FileRow[], overrides: Partial<FileApi> = {}) {
  return {
    listFiles: vi.fn(async (_path: string) => rows),
    fetchFile: vi.fn(async () => ({ ok: true as const, value: null })),
    dropDownload: vi.fn(async () => ({ ok: true as const, value: null })),
    ...overrides,
  }
}

function mountTree(files: FileApi, open: (path: string) => void = vi.fn()) {
  let firstError: string | undefined
  let tree!: ReturnType<typeof useFileTree>
  const wrapper = mount(
    defineComponent({
      setup() {
        tree = useFileTree(files, open)
        firstError = tree.errorMessage.value
        return () => h('div')
      },
    }),
  )
  return { tree, wrapper, open, getFirstError: () => firstError }
}

describe('useFileTree', () => {
  it('draws no error before the folder is first listed', () => {
    const { getFirstError, wrapper } = mountTree(createFilesStub([]))

    expect(getFirstError()).toBe('')
    wrapper.unmount()
  })

  it('starts with empty folder and error message before the initial listing resolves', async () => {
    const files = createFilesStub([], {
      listFiles: vi.fn(() => new Promise<FileRow[]>(() => undefined)),
    })
    const { tree, wrapper } = mountTree(files)

    expect(tree.folder.value).toBe('')
    expect(tree.errorMessage.value).toBe('')
    expect(tree.rows.value).toStrictEqual([])
    wrapper.unmount()
  })

  it('marks only the tapped row as downloading, clears prior error, and marks it present after fetch', async () => {
    let finishFetch: () => void = () => undefined
    const files = createFilesStub([list, guide], {
      fetchFile: vi.fn(
        () =>
          new Promise<{ ok: true; value: null }>((resolve) => {
            finishFetch = () => resolve({ ok: true, value: null })
          }),
      ),
      dropDownload: vi.fn(async () => ({ ok: false as const, error: 'unsent changes' })),
    })
    const open = vi.fn()
    const { tree, wrapper } = mountTree(files, open)
    await flushPromises()

    await tree.dropDownload(tree.rows.value[0]!)
    expect(tree.errorMessage.value).toBe('unsent changes')

    const downloadPromise = tree.tap(tree.rows.value[1]!)
    expect(tree.errorMessage.value).toBe('')
    expect(tree.rows.value[0]?.isDownloading).toBe(false)
    expect(tree.rows.value[1]?.isDownloading).toBe(true)

    finishFetch()
    await downloadPromise
    await flushPromises()

    expect(tree.errorMessage.value).toBe('')
    expect(tree.rows.value[1]?.isDownloading).toBe(false)
    expect(tree.rows.value[1]?.isAbsent).toBe(false)
    expect(open).toHaveBeenCalledExactlyOnceWith('Books/Guide.pdf')
    wrapper.unmount()
  })

  it('clears prior error message when dropDownload begins', async () => {
    let finishDrop: () => void = () => undefined
    const files = createFilesStub([list], {
      dropDownload: vi
        .fn()
        .mockResolvedValueOnce({ ok: false as const, error: 'first failure' })
        .mockImplementationOnce(
          () =>
            new Promise<{ ok: true; value: null }>((resolve) => {
              finishDrop = () => resolve({ ok: true, value: null })
            }),
        ),
    })
    const { tree, wrapper } = mountTree(files)
    await flushPromises()

    await tree.dropDownload(tree.rows.value[0]!)
    expect(tree.errorMessage.value).toBe('first failure')

    const secondDrop = tree.dropDownload(tree.rows.value[0]!)
    expect(tree.errorMessage.value).toBe('')
    finishDrop()
    await secondDrop
    wrapper.unmount()
  })

  it('ignores rejection from a superseded show call', async () => {
    const rejections = new Map<string, (err: Error) => void>()
    const resolves = new Map<string, (rows: FileRow[]) => void>()
    const files = createFilesStub([list], {
      listFiles: vi.fn((path: string) => {
        if (path === '') return Promise.resolve([list])
        return new Promise<FileRow[]>((resolve, reject) => {
          resolves.set(path, resolve)
          rejections.set(path, reject)
        })
      }),
    })
    const { tree, wrapper } = mountTree(files)
    await flushPromises()

    const first = tree.show('Books')
    const second = tree.show('Notes')
    resolves.get('Notes')?.([guide])
    await second
    rejections.get('Books')?.(new Error('stale failure'))
    await first

    expect(tree.folder.value).toBe('Notes')
    expect(tree.errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('ignores list rejection and download completion after unmount', async () => {
    let rejectShow: (err: Error) => void = () => undefined
    let finishFetch: () => void = () => undefined
    const files = createFilesStub([guide], {
      listFiles: vi
        .fn()
        .mockResolvedValueOnce([guide])
        .mockImplementationOnce(
          () =>
            new Promise<FileRow[]>((_resolve, reject) => {
              rejectShow = reject
            }),
        ),
      fetchFile: vi.fn(
        () =>
          new Promise<{ ok: true; value: null }>((resolve) => {
            finishFetch = () => resolve({ ok: true, value: null })
          }),
      ),
    })
    const open = vi.fn()
    const { tree, wrapper } = mountTree(files, open)
    await flushPromises()

    const showPromise = tree.show('Books')
    const tapPromise = tree.tap(tree.rows.value[0]!)
    wrapper.unmount()

    rejectShow(new Error('after unmount'))
    finishFetch()
    await Promise.all([showPromise, tapPromise])

    expect(tree.errorMessage.value).toBe('')
    expect(open).not.toHaveBeenCalled()
  })
})
