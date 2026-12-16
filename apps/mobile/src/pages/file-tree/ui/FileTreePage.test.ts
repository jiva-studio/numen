/**
 * What the person sees and does in the files of a vault on the phone: which files are not
 * downloaded, what a tap does to them, and what removing a download does.
 */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { FileApi, FileRow } from '@/entities/file'
import FileTreePage from './FileTreePage.vue'

const NOT_DOWNLOADED = 'Not downloaded'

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

function createFilesStub(
  rows: FileRow[],
  answers: Partial<Pick<FileApi, 'fetchFile' | 'dropDownload'>> = {},
) {
  return {
    listFiles: vi.fn(async (_path: string) => rows),
    fetchFile: vi.fn(async () => ({ ok: true as const, value: null })),
    dropDownload: vi.fn(async () => ({ ok: true as const, value: null })),
    ...answers,
  }
}

async function showFiles(files: FileApi) {
  const page = mount(FileTreePage, { props: { files } })
  await flushPromises()
  return page
}

const rowOf = (page: Awaited<ReturnType<typeof showFiles>>, name: string) =>
  page.findAll('[data-testid="file-row"]').find((row) => row.text().includes(name))

describe('FileTreePage listing', () => {
  it('lists every file and marks absent files as not downloaded', async () => {
    const page = await showFiles(createFilesStub([list, guide]))

    expect(page.findAll('[data-testid="file-row"]')).toHaveLength(2)
    expect(rowOf(page, 'Guide.pdf')?.text()).toContain(NOT_DOWNLOADED)
    expect(rowOf(page, 'Shopping list.md')?.text()).not.toContain(NOT_DOWNLOADED)
  })
})

describe('FileTreePage tapping a file', () => {
  it('opens a downloaded file without calling fetchFile', async () => {
    const files = createFilesStub([list, guide])
    const page = await showFiles(files)

    await rowOf(page, 'Shopping list.md')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(files.fetchFile).not.toHaveBeenCalled()
    expect(page.emitted('open')).toStrictEqual([['Shopping list.md']])
  })

  it('downloads an absent file and emits open once it finishes', async () => {
    const files = createFilesStub([guide])
    const page = await showFiles(files)

    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(files.fetchFile).toHaveBeenCalledExactlyOnceWith('Books/Guide.pdf')
    expect(page.emitted('open')).toStrictEqual([['Books/Guide.pdf']])
  })

  it('shows downloading state until fetchFile settles and emits open only after', async () => {
    let finish: () => void = () => undefined
    const files = createFilesStub([guide], {
      fetchFile: vi.fn(
        () =>
          new Promise<{ ok: true; value: null }>((resolve) => {
            finish = () => resolve({ ok: true, value: null })
          }),
      ),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')

    expect(rowOf(page, 'Guide.pdf')?.text()).toContain('Downloading')
    expect(page.emitted('open')).toBeUndefined()
    finish()
    await flushPromises()
    expect(files.fetchFile).toHaveBeenCalledTimes(1)
    expect(page.emitted('open')).toHaveLength(1)
  })

  it('ignores a second tap while a download is already in flight', async () => {
    const files = createFilesStub([guide], {
      fetchFile: vi.fn(() => new Promise<{ ok: true; value: null }>(() => undefined)),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')
    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')

    expect(files.fetchFile).toHaveBeenCalledTimes(1)
  })

  it('shows the error message and does not emit open when fetchFile returns a failure', async () => {
    const files = createFilesStub([guide], {
      fetchFile: vi.fn(async () => ({
        ok: false as const,
        error: 'Could not reach the sync server',
      })),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(page.find('[data-testid="error"]').text()).toContain('Could not reach the sync server')
    expect(page.emitted('open')).toBeUndefined()
    expect(rowOf(page, 'Guide.pdf')?.text()).toContain(NOT_DOWNLOADED)
  })
})

describe('FileTreePage removing a download', () => {
  it('shows the remove button only for downloaded files', async () => {
    const page = await showFiles(createFilesStub([list, guide]))

    expect(rowOf(page, 'Shopping list.md')?.find('[data-testid="drop-download"]').exists()).toBe(
      true,
    )
    expect(rowOf(page, 'Guide.pdf')?.find('[data-testid="drop-download"]').exists()).toBe(false)
  })

  it('marks the row not downloaded after dropDownload succeeds', async () => {
    const files = createFilesStub([list])
    const page = await showFiles(files)

    await rowOf(page, 'Shopping list.md')?.find('[data-testid="drop-download"]').trigger('click')
    await flushPromises()

    expect(files.dropDownload).toHaveBeenCalledExactlyOnceWith('Shopping list.md')
    expect(rowOf(page, 'Shopping list.md')?.text()).toContain(NOT_DOWNLOADED)
    expect(page.emitted('open')).toBeUndefined()
  })

  it('shows the error message and keeps the row downloaded when dropDownload refuses', async () => {
    const files = createFilesStub([list], {
      dropDownload: vi.fn(async () => ({
        ok: false as const,
        error: 'The file has changes that are not sent',
      })),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Shopping list.md')?.find('[data-testid="drop-download"]').trigger('click')
    await flushPromises()

    expect(page.find('[data-testid="error"]').text()).toContain(
      'The file has changes that are not sent',
    )
    expect(rowOf(page, 'Shopping list.md')?.text()).not.toContain(NOT_DOWNLOADED)
  })
})

describe('FileTreePage thrown rejections', () => {
  it('clears downloading state and shows an error when fetchFile rejects', async () => {
    const files = createFilesStub([guide], {
      fetchFile: vi.fn(() => Promise.reject(new Error('the link broke'))),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Guide.pdf')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(rowOf(page, 'Guide.pdf')?.text()).not.toContain('Downloading')
    expect(rowOf(page, 'Guide.pdf')?.text()).toContain(NOT_DOWNLOADED)
    expect(page.find('[data-testid="error"]').exists()).toBe(true)
    expect(page.emitted('open')).toBeUndefined()
  })

  it('shows an error and keeps the row downloaded when dropDownload rejects', async () => {
    const files = createFilesStub([list], {
      dropDownload: vi.fn(() => Promise.reject(new Error('the link broke'))),
    })
    const page = await showFiles(files)

    await rowOf(page, 'Shopping list.md')?.find('[data-testid="drop-download"]').trigger('click')
    await flushPromises()

    expect(page.find('[data-testid="error"]').exists()).toBe(true)
    expect(rowOf(page, 'Shopping list.md')?.text()).not.toContain(NOT_DOWNLOADED)
  })
})

describe('FileTreePage folder navigation', () => {
  const books: FileRow = { path: 'Books', name: 'Books', isFolder: true, isAbsent: false }
  const notes: FileRow = { path: 'Notes', name: 'Notes', isFolder: true, isAbsent: false }
  const inBooks: FileRow = {
    path: 'Books/Atlas.md',
    name: 'Atlas.md',
    isFolder: false,
    isAbsent: false,
  }
  const inNotes: FileRow = {
    path: 'Notes/Diary.md',
    name: 'Diary.md',
    isFolder: false,
    isAbsent: false,
  }

  it('displays the last tapped folder when listFiles responses arrive out of order', async () => {
    const answers = new Map<string, (rows: FileRow[]) => void>()
    const files = createFilesStub([books, notes])
    files.listFiles.mockImplementation((path: string) =>
      path === ''
        ? Promise.resolve([books, notes])
        : new Promise<FileRow[]>((resolve) => answers.set(path, resolve)),
    )
    const page = await showFiles(files)

    await rowOf(page, 'Books')?.get('[data-testid="row-tap"]').trigger('click')
    await rowOf(page, 'Notes')?.get('[data-testid="row-tap"]').trigger('click')
    answers.get('Notes')?.([inNotes])
    await flushPromises()
    answers.get('Books')?.([inBooks])
    await flushPromises()

    expect(
      page.findAll('[data-testid="file-row"]').map((row) => row.get('span').text()),
    ).toStrictEqual(['Diary.md'])
  })

  it('clears the error alert when a subsequent folder listing succeeds', async () => {
    const files = createFilesStub([books])
    files.listFiles.mockImplementationOnce(() => Promise.resolve([books]))
    files.listFiles.mockImplementationOnce(() => Promise.reject(new Error('the link broke')))
    files.listFiles.mockImplementationOnce(() => Promise.resolve([inBooks]))
    const page = await showFiles(files)

    await rowOf(page, 'Books')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()
    expect(page.find('[data-testid="error"]').exists()).toBe(true)

    await rowOf(page, 'Books')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()
    expect(page.find('[data-testid="error"]').exists()).toBe(false)
  })

  it('renders nothing from a listing that resolves after unmount', async () => {
    let answer: (rows: FileRow[]) => void = () => undefined
    const files = createFilesStub([books])
    files.listFiles.mockImplementation(
      () => new Promise<FileRow[]>((resolve) => (answer = resolve)),
    )
    const page = mount(FileTreePage, { props: { files } })
    await flushPromises()
    page.unmount()
    answer([inBooks])
    await flushPromises()

    expect(page.findAll('[data-testid="file-row"]')).toHaveLength(0)
  })
})
