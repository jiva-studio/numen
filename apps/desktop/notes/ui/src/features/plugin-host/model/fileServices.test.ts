/**
 * The files of the vault as a plugin's tabs are given them, and the icons the window draws
 * commands and entries with.
 */
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { Folder, FolderOpen } from '@lucide/vue'
import { COMMAND, findIcon } from '@/shared/model/command'
import { createDownloads } from '@/entities/file'
import { asValue } from '@numen/result'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createIconHost, createVaultFiles, syncFileProvider } from './fileServices'

const target = {
  tab: 't',
  kind: null,
  vault: { id: 'v', name: 'V' },
  isReady: true,
  path: 'target',
  title: '',
  file: '',
  source: null,
}

const readUnknownProgress = async () => asValue({ isKnown: false, bytesDone: 0, bytesTotal: 0 })

const api = createAnsweredApi({
  files: {
    listFiles: (request) => ({
      entries: [
        { path: `${request.path}/a.md`, name: 'a.md', isFolder: false, isNote: true, type: '' },
      ],
    }),
    readTextFile: (request) => ({
      text: 'Milk\r\nBread\r\n',
      fileStat: { path: request.path, size: 13n, mtime: 7n, hash: 'h1', version: 2n },
    }),
    writeTextFile: (request) =>
      request.baseline && request.baseline.hash !== 'h1'
        ? { error: NOTE_ERROR_CODE.CONFLICT }
        : {
            fileStat: {
              path: request.path,
              size: BigInt(request.text.length),
              mtime: 8n,
              hash: 'h2',
              version: 3n,
            },
          },
  },
})

const setup = () => {
  const downloads = createDownloads({
    fetchFile: async () => undefined,
    getDownloadProgress: readUnknownProgress,
  })
  const createUntitledNote = vi.fn()
  const runCommand = vi.fn(() => Promise.resolve())
  const files = createVaultFiles({
    listFiles: api.vault.file.listFiles,
    readTextFile: api.vault.file.readTextFile,
    writeTextFile: api.vault.file.writeTextFile,
    downloads,
    making: { createUntitledNote } as never,
    getTarget: () => target as never,
    runCommand,
  })
  return { files, createUntitledNote, runCommand, downloads }
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('the files of the vault a plugin is handed', () => {
  it('list a folder as the vault lists it', async () => {
    const { files } = setup()

    expect(await files.list('dir')).toStrictEqual([
      { path: 'dir/a.md', name: 'a.md', isFolder: false, isNote: true, type: 'note' },
    ])
  })

  it('move a path through the move command, answered in the command words', async () => {
    const { files, runCommand } = setup()

    await files.move('a.md', 'dir/a.md')

    expect(runCommand).toHaveBeenCalledWith(
      'app:file.move',
      { ...target, path: 'a.md' },
      'dir/a.md',
    )
  })

  it('make a folder through the createFolder command, answered in the command words', async () => {
    const { files, runCommand } = setup()

    await files.createFolder('dir')

    expect(runCommand).toHaveBeenCalledWith('app:folder.create', target, 'dir')
  })

  it('make a note in a folder and answer at its current position, or no path where none was made', async () => {
    const { files, createUntitledNote } = setup()
    createUntitledNote.mockResolvedValueOnce('dir/Untitled.md').mockResolvedValueOnce('')

    expect(await files.createNote('dir')).toBe('dir/Untitled.md')
    expect(await files.createNote('dir')).toBe('')
    expect(createUntitledNote).toHaveBeenCalledWith('dir')
  })

  it('read a text file whole, with the fingerprint of the file it came from', async () => {
    const { files } = setup()

    expect(await files.readText('lists/todo.txt')).toStrictEqual({
      ok: true,
      value: { text: 'Milk\r\nBread\r\n', at: '13:2:h1 7 lists/todo.txt' },
    })
  })

  it('write a text file over the fingerprint it was read with, and answer the fingerprint of the file written', async () => {
    const { files } = setup()

    expect(
      await files.writeText('lists/todo.txt', 'Milk\r\n', '13:2:h1 7 lists/todo.txt'),
    ).toStrictEqual({ ok: true, value: '6:3:h2 8 lists/todo.txt' })
    expect(await files.writeText('lists/new.txt', 'Tea\n', null)).toStrictEqual({
      ok: true,
      value: '4:3:h2 8 lists/new.txt',
    })
  })

  it('refuse a text file written over a file that changed since it was read', async () => {
    const { files } = setup()

    expect(
      await files.writeText('lists/todo.txt', 'Milk\n', '13:2:h0 7 lists/todo.txt'),
    ).toStrictEqual({ ok: false, error: 'changed' })
  })
})

describe('the icons the window draws with', () => {
  const entry = (path: string, isNote = true, isFolder = false) =>
    ({ path, name: path, isFolder, isNote, type: 'note' }) as const

  it('are all the host offers: no commands over a row', () => {
    expect(Object.keys(createIconHost({})).sort()).toStrictEqual(['getCommand', 'getEntry'])
  })

  it('draw a command with the icon the plugin that offers it gives it', () => {
    const icon = { name: 'PluginIcon' }
    const host = createIconHost({
      getPluginCommandIcon: (id) => (id === 'md.numen.x:a.b' ? icon : undefined),
    })

    expect(host.getCommand('md.numen.x:a.b')).toBe(icon)
    expect(host.getCommand('md.numen.y:a.b')).not.toBe(icon)
  })

  it('draw a command with the window’s icon, and an entry by what it is', () => {
    const host = createIconHost({})

    expect(host.getCommand(COMMAND.renameNote)).toBe(findIcon(COMMAND.renameNote))
    expect(host.getCommand('nothing at all')).toBeNull()
    expect(host.getEntry(entry('physics', true, true), false)).toBe(Folder)
    expect(host.getEntry(entry('physics', true, true), true)).toBe(FolderOpen)
  })
})

describe('the files kept on demand', () => {
  const listed = (entries: object[]) => ({
    listFiles: async () => entries as never,
    readTextFile: () => Promise.reject(new Error('a listing reads no text')),
    writeTextFile: () => Promise.reject(new Error('a listing writes no text')),
  })
  const absent = {
    path: 'a.mp4',
    name: 'a.mp4',
    isFolder: false,
    isNote: false,
    type: 'note',
    isAbsent: true,
    provider: 'p',
  }
  const here = { path: 'b.mp4', name: 'b.mp4', isFolder: false, isNote: false, type: 'note' }
  const folder = { path: 'dir', name: 'dir', isFolder: true, isNote: false, type: 'note' }
  const createFiles = (
    entries: object[],
    downloads = createDownloads({
      fetchFile: async () => undefined,
      getDownloadProgress: readUnknownProgress,
    }),
  ) => ({
    downloads,
    files: createVaultFiles({
      ...listed(entries),
      downloads,
      making: {} as never,
      getTarget: () => target as never,
      runCommand: vi.fn(),
    }),
  })

  it('give a file that is here the provider the listing showed, a folder and an absent file none', async () => {
    const { files } = createFiles([absent, here, folder])

    const [a, b, c] = await files.list('')

    expect([a?.provider, b?.provider, c?.provider]).toStrictEqual(['p', 'p', undefined])
    expect(a?.isAbsent).toBe(true)
  })

  it('give no provider before a listing showed an absent file', async () => {
    const { files } = createFiles([here])

    expect((await files.list(''))[0]?.provider).toBeUndefined()
  })

  it('drop the cached provider once cleared, so a later listing with no absent file attaches none', async () => {
    let entries: object[] = [absent, here]
    const downloads = createDownloads({
      fetchFile: async () => undefined,
      getDownloadProgress: readUnknownProgress,
    })
    const files = createVaultFiles({
      listFiles: async () => entries as never,
      readTextFile: () => Promise.reject(new Error('a listing reads no text')),
      writeTextFile: () => Promise.reject(new Error('a listing writes no text')),
      downloads,
      making: {} as never,
      getTarget: () => target as never,
      runCommand: vi.fn(),
    })

    expect((await files.list(''))[1]?.provider).toBe('p')

    entries = [here]
    files.clearProvider()

    expect((await files.list(''))[0]?.provider).toBeUndefined()

    entries = [absent, here]
    expect((await files.list(''))[1]?.provider).toBe('p')
  })

  it('ignore an in-flight listing that finishes after the cached provider was cleared', async () => {
    let finishFirst: (entries: object[]) => void = () => undefined
    let callCount = 0
    const downloads = createDownloads({
      fetchFile: async () => undefined,
      getDownloadProgress: readUnknownProgress,
    })
    const files = createVaultFiles({
      listFiles: () => {
        callCount += 1
        if (callCount === 1) {
          return new Promise((resolve) => {
            finishFirst = resolve
          }) as never
        }
        return Promise.resolve([here]) as never
      },
      readTextFile: () => Promise.reject(new Error('a listing reads no text')),
      writeTextFile: () => Promise.reject(new Error('a listing writes no text')),
      downloads,
      making: {} as never,
      getTarget: () => target as never,
      runCommand: vi.fn(),
    })

    const pending = files.list('')
    files.clearProvider()
    finishFirst([absent, here])

    const stale = await pending
    expect(stale[1]?.provider).toBeUndefined()
    expect((await files.list(''))[0]?.provider).toBeUndefined()
  })

  it('drop the cached provider on vault-wide changes and plugin list updates, not path-scoped changes', async () => {
    let entries: object[] = [absent, here]
    let notifyVaultChange: (event: {
      paths?: readonly string[]
      renamed?: readonly { from: string; to: string }[]
    }) => void = () => undefined
    const plugins = ref<readonly object[]>([{ id: 'p' }])
    const downloads = createDownloads({
      fetchFile: async () => undefined,
      getDownloadProgress: readUnknownProgress,
    })
    const files = createVaultFiles({
      listFiles: async () => entries as never,
      readTextFile: () => Promise.reject(new Error('a listing reads no text')),
      writeTextFile: () => Promise.reject(new Error('a listing writes no text')),
      downloads,
      making: {} as never,
      getTarget: () => target as never,
      runCommand: vi.fn(),
    })
    syncFileProvider(
      files,
      (_id, handler) => {
        notifyVaultChange = handler
      },
      plugins,
    )

    expect((await files.list(''))[1]?.provider).toBe('p')

    entries = [here]
    notifyVaultChange({ paths: ['a.mp4'] })
    expect((await files.list(''))[0]?.provider).toBe('p')

    notifyVaultChange({})
    expect((await files.list(''))[0]?.provider).toBeUndefined()

    entries = [absent, here]
    expect((await files.list(''))[1]?.provider).toBe('p')

    entries = [here]
    plugins.value = []
    expect((await files.list(''))[0]?.provider).toBeUndefined()
  })

  it('list a download that is running as downloading, and tell the plugin when one starts or ends', async () => {
    let finish: () => void = () => undefined
    const downloads = createDownloads({
      fetchFile: () => new Promise<void>((done) => (finish = done)),
      getDownloadProgress: readUnknownProgress,
    })
    const { files } = createFiles([absent], downloads)
    const told: (readonly string[])[] = []
    files.watchDownloads?.((paths) => told.push(paths))

    const download = downloads.fetch('a.mp4')
    expect((await files.list(''))[0]?.isDownloading).toBe(true)
    finish()
    await download

    expect((await files.list(''))[0]?.isDownloading).toBeUndefined()
    expect(told).toStrictEqual([['a.mp4'], ['a.mp4']])
  })

  it('give a download that runs the share of the file brought, once its size is known', async () => {
    let finish: () => void = () => undefined
    let tick: () => void = () => undefined
    const downloads = createDownloads(
      {
        fetchFile: () => new Promise<void>((done) => (finish = done)),
        getDownloadProgress: async () => asValue({ isKnown: true, bytesDone: 12, bytesTotal: 48 }),
      },
      { every: (task) => ((tick = task), () => undefined) },
    )
    const { files } = createFiles([absent], downloads)
    const told: (readonly string[])[] = []
    files.watchDownloads?.((paths) => told.push(paths))

    const download = downloads.fetch('a.mp4')
    expect((await files.list(''))[0]?.downloadProgress).toBeUndefined()
    tick()
    await vi.waitFor(() => expect(told).toHaveLength(2))

    expect((await files.list(''))[0]?.downloadProgress).toBe(0.25)
    finish()
    await download
  })
})
