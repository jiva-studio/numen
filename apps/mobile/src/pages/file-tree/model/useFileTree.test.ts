import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { Core, FileRow } from '@/entities/core'
import { useFileTree } from './useFileTree'

const start = vi.hoisted(() => ({ startCore: vi.fn() }))

vi.mock('@/entities/core', () => start)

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

function mountTree(open: (path: string) => void = vi.fn()) {
  let tree!: ReturnType<typeof useFileTree>
  const wrapper = mount(
    defineComponent({
      setup() {
        tree = useFileTree(open)
        return () => h('div')
      },
    }),
  )
  return { tree, wrapper, open }
}

function coreWith(
  rows: FileRow[],
  overrides: Partial<Pick<Core, 'listFiles' | 'fetchFile' | 'dropDownload'>> = {},
) {
  const core = {
    listFiles: vi.fn(async (_path: string) => rows),
    fetchFile: vi.fn(async () => ({ ok: true as const, value: null })),
    dropDownload: vi.fn(async () => ({ ok: true as const, value: null })),
    ...overrides,
  }
  start.startCore.mockResolvedValue(core)
  return core
}

beforeEach(() => {
  start.startCore.mockReset()
})

describe('useFileTree', () => {
  it('starts with empty folder and error message and ignores actions before core starts', async () => {
    start.startCore.mockImplementation(() => new Promise(() => undefined))
    const { tree, wrapper } = mountTree()

    expect(tree.folder.value).toBe('')
    expect(tree.errorMessage.value).toBe('')

    await tree.show('Books')
    await tree.tap({ ...guide, isDownloading: false })
    await tree.dropDownload({ ...list, isDownloading: false })

    expect(tree.rows.value).toStrictEqual([])
    expect(tree.errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('marks only the tapped row as downloading, clears prior error, and marks it present after fetch', async () => {
    let finishFetch: () => void = () => undefined
    coreWith([list, guide], {
      fetchFile: vi.fn(
        () =>
          new Promise<{ ok: true; value: null }>((resolve) => {
            finishFetch = () => resolve({ ok: true, value: null })
          }),
      ),
      dropDownload: vi.fn(async () => ({ ok: false as const, error: 'unsent changes' })),
    })
    const open = vi.fn()
    const { tree, wrapper } = mountTree(open)
    await flushPromises()

    // Produce an error first so download must clear it.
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
    coreWith([list], {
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
    const { tree, wrapper } = mountTree()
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
    coreWith([list], {
      listFiles: vi.fn((path: string) => {
        if (path === '') return Promise.resolve([list])
        return new Promise<FileRow[]>((resolve, reject) => {
          resolves.set(path, resolve)
          rejections.set(path, reject)
        })
      }),
    })
    const { tree, wrapper } = mountTree()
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
    coreWith([guide], {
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
    const { tree, wrapper } = mountTree(open)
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
