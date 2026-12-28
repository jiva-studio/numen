/**
 * What a plugin may do through the window, the notes and the files it is
 * handed: the reads need `vault:read`, the writes need `vault:write`.
 */
import { describe, expect, it, vi } from 'vitest'
import {
  isUnsavedBuffersError,
  UnsavedBuffersError,
  type BufferEditor,
  type HostServices,
  type VaultNotes,
} from '@numen/plugin-sdk'
import { asFailure, asValue } from '@numen/result'
import { createMockCommandsHost } from '@numen/plugin-sdk/testing'
import { createPluginParts } from './context'
import type { PluginContextHost } from './contextHostTypes'
import { createTestContextHost } from '../testing/contextHost'

const createEmptyHost = (): PluginContextHost => createTestContextHost()

const createOpenBuffer = () => ({
  close: vi.fn(() => Promise.resolve(true)),
  discard: vi.fn(),
})

const createServices = () => {
  const workspace: any = {
    files: { open: vi.fn() },
    messages: { showError: vi.fn() },
  }
  const notes: any = {
    listRelatedNotes: vi.fn(() => Promise.resolve([])),
    getHeadings: vi.fn(() => Promise.resolve(new Map())),
    findNotes: vi.fn(() => Promise.resolve([])),
    read: vi.fn(() => Promise.resolve({ body: 'Example prose.' })),
    readProperties: vi.fn(() => Promise.resolve({ title: 'Example' })),
    createUntitledNote: vi.fn(() => Promise.resolve('Untitled.md')),
    writeBody: vi.fn(() => Promise.resolve('next')),
  }
  const relations: any = {
    roles: ['parent', 'child', 'jump'],
    getNoteConnection: vi.fn(() => Promise.resolve(asValue({}))),
    saveNoteConnection: vi.fn(() => Promise.resolve(asValue(undefined))),
    deleteNoteConnectionSide: vi.fn(() => Promise.resolve(asValue(undefined))),
    deleteNoteConnection: vi.fn(() => Promise.resolve(asValue(undefined))),
    join: vi.fn(() => Promise.resolve(asValue(undefined))),
    createRelated: vi.fn(() => Promise.resolve(asValue('a.md'))),
    listBacklinks: vi.fn(() => Promise.resolve([])),
    resolveLinks: vi.fn(() => Promise.resolve([])),
  }
  const files: any = {
    list: vi.fn(() => Promise.resolve([])),
    move: vi.fn(() => Promise.resolve()),
    createFolder: vi.fn(() => Promise.resolve()),
    createNote: vi.fn(() => Promise.resolve('a.md')),
    readText: vi.fn(() => Promise.resolve(asValue({ text: 'Milk\n', at: 'first' }))),
    writeText: vi.fn(() => Promise.resolve(asValue('next'))),
  }
  const buffers: any = {
    open: vi.fn(createOpenBuffer),
    track: vi.fn(() => ({ dispose: vi.fn() })),
    addFlushHandler: vi.fn(() => ({ dispose: vi.fn() })),
  }
  const commands = createMockCommandsHost()
  const host = createTestContextHost({
    vault: {
      getBuffers: () => buffers,
      getNotes: () => notes,
      getRelations: () => relations,
      getFiles: () => files,
    },
    window: { getWorkspace: () => workspace, getCommands: () => commands },
  })
  return { host, workspace, notes, relations, files, buffers, commands }
}

const createContext = (permissions: readonly string[]) => {
  const services = createServices()
  const context = createPluginParts('md.numen.sample', services.host, {
    id: 'md.numen.sample',
    name: 'Sample',
    version: '1.0.0',
    permissions,
  })
  return { ...services, context }
}

type Call = (services: HostServices) => unknown

const NOTE_WRITES: Record<string, Call> = {
  createUntitledNote: (c) => c.vault.notes!.createUntitledNote(),
  writeBody: (c) => c.vault.notes!.writeBody('a.md', 'Prose.', { body: '', at: 'original' }),
}

const NOTE_READS: Record<string, Call> = {
  listRelatedNotes: (c) => c.vault.notes!.listRelatedNotes(['Notes/Example.md']),
  getHeadings: (c) => c.vault.notes!.getHeadings(['Notes/Example.md']),
  findNotes: (c) => c.vault.notes!.findNotes('Example', 5),
  read: (c) => c.vault.notes!.read('Notes/Example.md'),
  readProperties: (c) => c.vault.notes!.readProperties('Notes/Example.md'),
}

const RELATION_WRITES: Record<string, Call> = {
  saveNoteConnection: (c) =>
    c.vault.relations!.saveNoteConnection({
      first: 'a.md',
      second: 'b.md',
      role: 'child',
      type: '',
      firstSide: { label: '', marker: 'arrow', note: '' },
      secondSide: null,
    }),
  deleteNoteConnectionSide: (c) => c.vault.relations!.deleteNoteConnectionSide('a.md', 'b.md'),
  deleteNoteConnection: (c) => c.vault.relations!.deleteNoteConnection('a.md', 'b.md'),
  join: (c) => c.vault.relations!.join('a.md', 'b.md', { role: 'child' }),
  createRelated: (c) => c.vault.relations!.createRelated({ from: 'a.md', role: 'child' }),
}

const RELATION_READS: Record<string, Call> = {
  getNoteConnection: (c) => c.vault.relations!.getNoteConnection('a.md', 'b.md'),
  listBacklinks: (c) => c.vault.relations!.listBacklinks('a.md'),
  resolveLinks: (c) => c.vault.relations!.resolveLinks('See [[Example]].'),
}

describe('the relationships a plugin writes', () => {
  it.each(Object.entries(RELATION_WRITES))(
    'fail through %s without vault:write',
    async (name, call) => {
      const { context } = createContext(['vault:read'])

      await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
        `Plugin "md.numen.sample" lacks required permission "vault:write" for relations.${name}`,
      )
    },
  )

  it.each(Object.entries(RELATION_WRITES))(
    'are written through %s with vault:write',
    async (_, call) => {
      const { context } = createContext(['vault:write'])

      await expect(Promise.resolve().then(() => call(context.host))).resolves.not.toThrow()
    },
  )

  it.each(Object.entries(RELATION_READS))(
    'fail through %s without vault:read',
    async (name, call) => {
      const { context } = createContext(['vault:write'])

      await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
        `Plugin "md.numen.sample" lacks required permission "vault:read" for relations.${name}`,
      )
    },
  )

  it.each(Object.entries(RELATION_READS))(
    'are read through %s with vault:read',
    async (_, call) => {
      const { context } = createContext(['vault:read'])

      await expect(Promise.resolve().then(() => call(context.host))).resolves.not.toThrow()
    },
  )

  it('pass the roles the window offers', () => {
    const { context } = createContext([])

    expect(context.host.vault.relations!.roles).toStrictEqual(['parent', 'child', 'jump'])
  })
})

const FILE_WRITES: Record<string, Call> = {
  move: (c) => c.vault.files!.move('a.md', 'b.md'),
  createFolder: (c) => c.vault.files!.createFolder('dir'),
  createNote: (c) => c.vault.files!.createNote('dir'),
}

describe('a note a plugin reads and writes', () => {
  it.each(Object.entries(NOTE_WRITES))(
    'fails through %s without vault:write',
    async (name, call) => {
      const { context } = createContext(['vault:read'])

      await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
        `Plugin "md.numen.sample" lacks required permission "vault:write" for notes.${name}`,
      )
    },
  )

  it.each(Object.entries(NOTE_WRITES))(
    'is written through %s with vault:write',
    async (_, call) => {
      const { context } = createContext(['vault:write'])

      await expect(Promise.resolve().then(() => call(context.host))).resolves.not.toThrow()
    },
  )

  it.each(Object.entries(NOTE_READS))('fails through %s without vault:read', async (name, call) => {
    const { context, notes } = createContext(['vault:write'])

    await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
      `Plugin "md.numen.sample" lacks required permission "vault:read" for notes.${name}`,
    )
    expect(notes[name as keyof VaultNotes]).not.toHaveBeenCalled()
  })

  it.each(Object.entries(NOTE_READS))('is read through %s with vault:read', async (name, call) => {
    const { context, notes } = createContext(['vault:read'])

    await call(context.host)

    expect(notes[name as keyof VaultNotes]).toHaveBeenCalledOnce()
  })

  it('a related-notes read sends its paths and depth to the editor service unchanged', async () => {
    const { context, notes } = createContext(['vault:read'])

    await context.host.vault.notes!.listRelatedNotes(['Notes/Example.md', 'Notes/Other.md'], 2)
    await context.host.vault.notes!.listRelatedNotes(['Notes/Example.md'])

    expect(notes.listRelatedNotes).toHaveBeenNthCalledWith(
      1,
      ['Notes/Example.md', 'Notes/Other.md'],
      2,
    )
    expect(notes.listRelatedNotes).toHaveBeenNthCalledWith(2, ['Notes/Example.md'])
  })

  it('is read with vault:read and without vault:write', async () => {
    const { context, notes } = createContext(['vault:read'])

    const note = await context.host.vault.notes!.read('Notes/Example.md')

    expect(note).toStrictEqual({ body: 'Example prose.' })
    expect(notes.read).toHaveBeenCalledWith('Notes/Example.md')
  })

  it('is written and not read with vault:write and without vault:read', async () => {
    const { context, notes } = createContext(['vault:write'])

    const observed = { body: 'Example prose.', at: 'first' }
    await context.host.vault.notes!.writeBody('Notes/Example.md', 'New prose.', observed)

    expect(notes.writeBody).toHaveBeenCalledWith('Notes/Example.md', 'New prose.', observed)
    await expect(context.host.vault.notes!.read('Notes/Example.md')).rejects.toThrowError(
      'Plugin "md.numen.sample" lacks required permission "vault:read" for notes.read',
    )
  })

  it('has no write of the whole note, only of its prose', () => {
    const { context } = createContext(['vault:read', 'vault:write'])

    expect(Object.keys(context.host.vault.notes ?? {})).not.toContain('write')
    expect(Object.keys(context.host.vault.notes ?? {})).toContain('writeBody')
  })
})

describe('a text file a plugin reads and writes whole', () => {
  it('is read with vault:read, as the window answers it', async () => {
    const { context, files } = createContext(['vault:read'])

    expect(await context.host.vault.files!.readText('lists/todo.txt')).toStrictEqual(
      asValue({ text: 'Milk\n', at: 'first' }),
    )
    expect(files.readText).toHaveBeenCalledWith('lists/todo.txt')
  })

  it('is written with vault:write over the fingerprint it was read with', async () => {
    const { context, files } = createContext(['vault:write'])

    expect(
      await context.host.vault.files!.writeText('lists/todo.txt', 'Milk\nBread\n', 'first'),
    ).toStrictEqual(asValue('next'))
    expect(files.writeText).toHaveBeenCalledWith('lists/todo.txt', 'Milk\nBread\n', 'first')
  })

  it('is neither read nor written without the permissions', async () => {
    const { context, files } = createContext([])

    await Promise.resolve(context.host.vault.files?.readText('lists/todo.txt')).catch(
      () => undefined,
    )
    await Promise.resolve(
      context.host.vault.files?.writeText('lists/todo.txt', 'Milk\n', 'first'),
    ).catch(() => undefined)

    expect(files.readText).not.toHaveBeenCalled()
    expect(files.writeText).not.toHaveBeenCalled()
  })
})

const EMPTY_BUFFER: any = {}

const EDITOR: BufferEditor = {
  read: async () => asFailure('notFound'),
  write: async () => asFailure('notFound'),
  isSameText: () => false,
  getText: () => '',
  canReplaceText: () => true,
  replaceText: () => undefined,
}

const BUFFER_WRITES: Record<string, Call> = {
  open: (c) => c.vault.buffers!.open('lists/todo.txt', EDITOR),
  track: (c) => c.vault.buffers!.track(EMPTY_BUFFER),
  addFlushHandler: (c) => c.vault.buffers!.addFlushHandler(vi.fn(() => Promise.resolve())),
}

describe('the open files a plugin passes the window', () => {
  it.each(Object.entries(BUFFER_WRITES))(
    'fail through %s without vault:write',
    async (name, call) => {
      const { context } = createContext(['vault:read'])

      await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
        `Plugin "md.numen.sample" lacks required permission "vault:write" for buffers.${name}`,
      )
    },
  )

  it.each(Object.entries(BUFFER_WRITES))(
    'are taken through %s with vault:write',
    async (_, call) => {
      const { context } = createContext(['vault:write'])

      await expect(Promise.resolve().then(() => call(context.host))).resolves.not.toThrow()
    },
  )

  it('are passed to the window the plugin runs in, and to none where the window made none', () => {
    const { context, buffers } = createContext(['vault:write'])
    context.host.vault.buffers!.track(EMPTY_BUFFER)

    expect(buffers.track).toHaveBeenCalledOnce()
    expect(
      createPluginParts('md.numen.sample', createEmptyHost(), {
        permissions: ['vault:write'],
      }),
    ).not.toHaveProperty('buffers')
  })
})

describe('the text a plugin could not write at quit', () => {
  const unsaved = [{ name: 'Decks.md', keep: vi.fn(), take: vi.fn() }]

  it('is reported to the window under the id of the plugin, whichever way it flushes', async () => {
    const { context, buffers } = createContext(['vault:write'])
    const flush = () => Promise.reject(new UnsavedBuffersError(unsaved))
    context.host.vault.buffers!.track({ flush })
    context.host.vault.buffers!.addFlushHandler(flush)

    const handed = [
      vi.mocked(buffers.track).mock.calls[0]![0].flush,
      vi.mocked(buffers.addFlushHandler).mock.calls[0]![0],
    ]
    for (const hand of handed) {
      const error: unknown = await hand().catch((caught: unknown) => caught)
      expect(isUnsavedBuffersError(error) && error.pluginId).toBe('md.numen.sample')
      expect(isUnsavedBuffersError(error) && error.unsaved).toEqual(unsaved)
    }
  })

  it('leaves any other failure of a flush as it was', async () => {
    const { context, buffers } = createContext(['vault:write'])
    const failure = new Error('disk gone')
    context.host.vault.buffers!.track({ flush: () => Promise.reject(failure) })

    const handed = vi.mocked(buffers.track).mock.calls[0]![0]

    await expect(handed.flush()).rejects.toBe(failure)
  })
})

describe('the registrations of a plugin in the open files', () => {
  it('are released when the plugin is disposed', () => {
    const { context, buffers } = createContext(['vault:write'])
    const released = vi.fn()
    vi.mocked(buffers.track).mockReturnValue({ dispose: released })
    vi.mocked(buffers.addFlushHandler).mockReturnValue({ dispose: released })

    context.host.vault.buffers!.track(EMPTY_BUFFER)
    context.host.vault.buffers!.addFlushHandler(vi.fn(() => Promise.resolve()))
    expect(context.plugin.identity.subscriptions).toHaveLength(2)
    context.subscriptions.disposeAll()

    expect(released).toHaveBeenCalledTimes(2)
  })
})

describe('a file a plugin opens through the window', () => {
  const openFile = () => {
    const { context, buffers } = createContext(['vault:write'])
    const openBuffer = createOpenBuffer()
    vi.mocked(buffers.open).mockReturnValue(openBuffer)
    const buffer = context.host.vault.buffers!.open('lists/todo.txt', EDITOR)
    return { context, buffers, openBuffer, buffer }
  }

  it('opens the file in the name of the plugin', () => {
    const { buffers } = openFile()

    expect(buffers.open).toHaveBeenCalledExactlyOnceWith(
      'md.numen.sample',
      'lists/todo.txt',
      EDITOR,
    )
  })

  it('is written and closed when the plugin is disposed', () => {
    const { context, openBuffer } = openFile()

    context.subscriptions.disposeAll()

    expect(openBuffer.close).toHaveBeenCalledOnce()
    expect(openBuffer.discard).not.toHaveBeenCalled()
  })

  it('stays with the plugin while its text cannot be written, and leaves it once closed', async () => {
    const { context, openBuffer, buffer } = openFile()
    openBuffer.close.mockResolvedValueOnce(false)

    expect(await buffer.close()).toBe(false)
    expect(context.plugin.identity.subscriptions).toHaveLength(1)

    expect(await buffer.close()).toBe(true)
    expect(context.plugin.identity.subscriptions).toHaveLength(0)
  })

  it('leaves the plugin once discarded', () => {
    const { context, openBuffer, buffer } = openFile()

    buffer.discard()

    expect(openBuffer.discard).toHaveBeenCalledOnce()
    expect(context.plugin.identity.subscriptions).toHaveLength(0)
  })
})

describe('a file a plugin lists and writes', () => {
  it.each(Object.entries(FILE_WRITES))(
    'fails through %s without vault:write',
    async (name, call) => {
      const { context } = createContext(['vault:read'])

      await expect(Promise.resolve().then(() => call(context.host))).rejects.toThrowError(
        `Plugin "md.numen.sample" lacks required permission "vault:write" for files.${name}`,
      )
    },
  )

  it.each(Object.entries(FILE_WRITES))(
    'is written through %s with vault:write',
    async (_, call) => {
      const { context } = createContext(['vault:write'])

      await expect(Promise.resolve().then(() => call(context.host))).resolves.not.toThrow()
    },
  )

  it('is listed with vault:read and without vault:write', async () => {
    const { context, files } = createContext(['vault:read'])

    await context.host.vault.files!.list('Notes')

    expect(files.list).toHaveBeenCalledWith('Notes')
  })

  it.each([
    ['vault:write', ['vault:write']],
    ['no permission', []],
  ])('fails to be listed with %s', async (_, permissions) => {
    const { context, files } = createContext(permissions)

    await expect(context.host.vault.files!.list('Notes')).rejects.toThrowError(
      'Plugin "md.numen.sample" lacks required permission "vault:read" for files.list',
    )
    expect(files.list).not.toHaveBeenCalled()
  })
})

describe('the commands and the workspace of the window', () => {
  it('reads the commands of the window and their items with no permission', () => {
    const { context, commands } = createContext([])
    const handler = vi.fn()
    context.host.ui.commands!.watch(handler)

    commands.setIds(['app:vault.create'])

    expect(context.host.ui.commands!.getIds()).toStrictEqual(['app:vault.create'])
    expect(handler).toHaveBeenLastCalledWith(['app:vault.create'])
  })

  it('opens a file with vault:read and shows an error without a permission', () => {
    const { context, workspace } = createContext(['vault:read'])

    context.host.ui.workspace!.files.open('a.md')
    context.host.ui.workspace!.messages.showError('no')

    expect(workspace.files.open).toHaveBeenCalledWith('a.md')
    expect(workspace.messages.showError).toHaveBeenCalledWith('no')
  })
})
