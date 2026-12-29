/**
 * The commands the plugins declare as the window reads them, and a run as the
 * window dispatches it and reads its result.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { createAnsweredClients } from '@/testing/coreAnswers'
import { createDeclaredCommandsApi } from './declaredCommands'

const request = {
  listCommands: vi.fn(),
  runPluginCommand: vi.fn(),
  listCommandItems: vi.fn(),
  listVersionItems: vi.fn(),
  deleteVersion: vi.fn(),
}

/** An item from the core always carries its plugin and its values, empty where it has none. */
const ITEM = { pluginId: '', detail: '', params: {} }

interface Listed {
  commands?: object[]
  slots?: { entry?: object }[]
  contentTypeByExtension?: Record<string, string>
  handlers?: object[]
  keybindings?: object[]
  slotPoints?: object[]
}

const readListing = async (asked: unknown[]) => (await request.listCommands(...asked)) as Listed

const createApi = () => {
  const clients = createAnsweredClients({
    pluginCommands: {
      runPluginCommand: request.runPluginCommand,
      listCommandItems: request.listCommandItems,
      listCommands: async (...asked: unknown[]) => ({
        commands: (await readListing(asked)).commands ?? [],
      }),
    },
    contributions: {
      // A message from the core always carries its maps and lists, empty where it has none.
      listContributions: async (...asked: unknown[]) => {
        const answer = await readListing(asked)
        return {
          handlers: [],
          keybindings: [],
          slotPoints: [],
          ...answer,
          slots: (answer.slots ?? []).map((one) =>
            one.entry ? { ...one, entry: { values: {}, ...one.entry } } : one,
          ),
        }
      },
      listContentTypes: async (...asked: unknown[]) => ({
        contentTypeByExtension: (await readListing(asked)).contentTypeByExtension ?? {},
      }),
    },
    textVersions: {
      listVersionItems: request.listVersionItems,
      deleteVersion: request.deleteVersion,
    },
  })
  return createDeclaredCommandsApi(
    clients.pluginCommands,
    clients.contributions,
    clients.textVersions,
  )
}

const listDeclaredCommands = (
  ...args: Parameters<ReturnType<typeof createApi>['listDeclaredCommands']>
) => createApi().listDeclaredCommands(...args)
const listDeclaredItemLists = (
  ...args: Parameters<ReturnType<typeof createApi>['listDeclaredItemLists']>
) => createApi().listDeclaredItemLists(...args)
const runDeclaredCommand = (
  ...args: Parameters<ReturnType<typeof createApi>['runDeclaredCommand']>
) => createApi().runDeclaredCommand(...args)
const runDeclaredHandler = (
  ...args: Parameters<ReturnType<typeof createApi>['runDeclaredHandler']>
) => createApi().runDeclaredHandler(...args)

const proofread = {
  pluginId: 'org.example.ink',
  id: 'ink.proofread',
  title: 'Proofread text',
  when: 'version.isLive',
  hasItems: true as const,
  arguments: [],
}

const convert = {
  pluginId: 'md.numen.pages',
  id: 'convert',
  title: 'Convert',
  when: "target.contentType == 'application/pdf'",
  arguments: [],
}

describe('the slot entries the plugins declare', () => {
  it('are read with what each places, its look, its group, its order and its condition', async () => {
    request.listCommands.mockResolvedValue({
      commands: [],
      contentTypeByExtension: { pdf: 'application/pdf' },
      slots: [
        {
          pluginId: 'org.example.ledger',
          entry: {
            slot: 'fileTree.context',
            placed: { case: 'submenu', value: 'ledger.new' },
            title: 'New ledger',
            icon: 'plus',
            group: '0-new',
            order: 0,
            when: 'isFolder && !isMultiple',
          },
        },
        {
          pluginId: 'org.example.ledger',
          entry: {
            slot: 'titleBar.status',
            placed: { case: 'view', value: 'balance' },
            title: '',
            icon: '',
            group: '',
            when: '',
          },
        },
        {
          pluginId: 'org.example.ledger',
          entry: {
            slot: 'titleBar.status',
            placed: { case: 'view', value: '' },
            title: '',
            icon: '',
            group: '',
            when: '',
          },
        },
        { pluginId: 'org.example.ledger' },
      ],
    })

    const { slots, contentTypes } = await listDeclaredCommands()

    expect(contentTypes).toStrictEqual({ pdf: 'application/pdf' })
    expect(slots).toStrictEqual([
      {
        pluginId: 'org.example.ledger',
        slot: 'fileTree.context',
        submenu: 'ledger.new',
        title: 'New ledger',
        iconName: 'plus',
        group: '0-new',
        order: 0,
        when: 'isFolder && !isMultiple',
      },
      { pluginId: 'org.example.ledger', slot: 'titleBar.status', view: 'balance' },
      { pluginId: 'org.example.ledger', slot: 'titleBar.status' },
      { pluginId: 'org.example.ledger', slot: '' },
    ])
  })
})

describe('the values of a slot entry', () => {
  it('are read with the entry, and absent where the entry holds none', async () => {
    request.listCommands.mockResolvedValue({
      commands: [],
      slots: [
        {
          pluginId: 'org.example.ledger',
          entry: {
            slot: 'titleBar.commands',
            placed: { case: 'command', value: 'app:file.open' },
            title: '',
            icon: '',
            group: '',
            when: '',
            values: { placement: 'split' },
          },
        },
        {
          pluginId: 'org.example.ledger',
          entry: {
            slot: 'titleBar.commands',
            placed: { case: 'command', value: 'ledger.sum' },
            title: '',
            icon: '',
            group: '',
            when: '',
            values: {},
          },
        },
      ],
    })

    const { slots } = await listDeclaredCommands()

    expect(slots).toStrictEqual([
      {
        pluginId: 'org.example.ledger',
        slot: 'titleBar.commands',
        command: 'app:file.open',
        values: { placement: 'split' },
      },
      { pluginId: 'org.example.ledger', slot: 'titleBar.commands', command: 'ledger.sum' },
    ])
  })
})

describe('the slots the plugins draw', () => {
  it('are read with the plugin and the title', async () => {
    request.listCommands.mockResolvedValue({
      commands: [],
      slotPoints: [
        { pluginId: 'org.example.plex', point: { slot: 'plexGraph.node', title: 'Over a node' } },
        {
          pluginId: 'org.example.plex',
          point: { slot: 'plexGraph.context', title: 'Menu', isMenu: true },
        },
      ],
    })

    const { slotPoints } = await listDeclaredCommands()

    expect(slotPoints).toStrictEqual([
      { pluginId: 'org.example.plex', slot: 'plexGraph.node', title: 'Over a node', menu: false },
      { pluginId: 'org.example.plex', slot: 'plexGraph.context', title: 'Menu', menu: true },
    ])
  })
})

describe('the commands the plugins declare', () => {
  it('are read with their arguments in order', async () => {
    request.listCommands.mockResolvedValue({
      commands: [
        {
          pluginId: 'org.example.sample',
          id: 'create-sample',
          title: 'Create a sample',
          arguments: [
            { name: 'title', title: 'Title', isRequired: true },
            { name: 'folder', title: 'Folder', isRequired: false },
          ],
        },
      ],
      slots: [],
    })

    const {
      commands: [one],
    } = await listDeclaredCommands()

    expect(one?.pluginId).toBe('org.example.sample')
    expect(one?.arguments).toStrictEqual([
      { name: 'title', title: 'Title', isRequired: true },
      { name: 'folder', title: 'Folder', isRequired: false },
    ])
  })

  it('are read with their condition, destination flag and the parts of their plugin', async () => {
    request.listCommands.mockResolvedValue({
      commands: [
        {
          pluginId: 'md.numen.tree',
          id: 'tree.revealNote',
          title: 'Show note in file tree',
          icon: 'folder-open',
          when: 'target.isNote',
          arguments: [],
        },
      ],
      slots: [],
    })

    const {
      commands: [one],
    } = await listDeclaredCommands()

    expect(one).toStrictEqual({
      pluginId: 'md.numen.tree',
      id: 'tree.revealNote',
      title: 'Show note in file tree',
      icon: 'folder-open',
      when: 'target.isNote',
      arguments: [],
    })
  })

  it('are read as offering items where the core marks them', async () => {
    request.listCommands.mockResolvedValue({
      commands: [{ ...proofread, hasItems: true }],
      slots: [],
    })

    const {
      commands: [one],
    } = await listDeclaredCommands()

    expect(one).toStrictEqual(proofread)
  })
})

describe('the confirmation a command declares', () => {
  const answers = {
    keeps: 'Keep',
    retainedNotice: 'No note changes',
    action: 'Delete',
    detail: 'Removed from',
  }
  const warns = { action: 'Erase', detail: 'For good', back: 'Type the name' }

  it('is read as the answers or the warns the core lists', async () => {
    request.listCommands.mockResolvedValue({
      commands: [
        { ...convert, answers },
        { ...proofread, hasItems: false, warns },
      ],
      slots: [],
    })

    const { commands } = await listDeclaredCommands()

    expect(commands[0]).toMatchObject({ answers })
    expect(commands[1]).toMatchObject({ warns })
  })

  it('is left out of a command that declares none', async () => {
    request.listCommands.mockResolvedValue({ commands: [convert], slots: [] })

    const { commands } = await listDeclaredCommands()

    expect(commands[0]).not.toHaveProperty('answers')
    expect(commands[0]).not.toHaveProperty('warns')
  })
})

describe('a run', () => {
  it('sends the file and values and returns the plugin message', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: 'Converted 3 pages',
      openedPath: 'a.md',
      params: { count: '3' },
    })

    const outcome = await runDeclaredCommand(convert, { path: 'a.pdf', values: { pages: '3' } })

    expect(outcome).toStrictEqual({
      ok: true,
      value: { message: 'Converted 3 pages', openedPath: 'a.md' },
      params: { count: '3' },
    })
    expect(request.runPluginCommand.mock.lastCall?.[0]).toMatchObject({
      pluginId: 'md.numen.pages',
      command: 'convert',
      path: 'a.pdf',
      arguments: { pages: '3' },
      itemId: '',
    })
  })

  it('of a command over no file is handed none', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: '',
      openedPath: '',
    })

    await runDeclaredCommand(
      { ...convert, when: 'window.isVaultReady' },
      { path: 'a.md', values: {} },
    )

    expect(request.runPluginCommand.mock.lastCall?.[0]).toMatchObject({ path: '' })
  })

  it('of a command over no file is handed the file a place named', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: '',
      openedPath: '',
    })

    await runDeclaredCommand(
      { ...convert, when: 'window.isVaultReady' },
      { path: 'Glaciers', values: {}, isTargetNamed: true },
    )

    expect(request.runPluginCommand.mock.lastCall?.[0]).toMatchObject({ path: 'Glaciers' })
  })

  it('that did not succeed answers why', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.INTERNAL,
      message: 'the disk is full',
      params: { disk: 'D' },
    })

    const outcome = await runDeclaredCommand(convert, { path: 'a.pdf', values: {} })

    expect(outcome).toStrictEqual({
      ok: false,
      error: 'the disk is full',
      params: { disk: 'D' },
    })
  })
})

describe('the items of a command', () => {
  it('are the items the core lists over the file for each command, in one request', async () => {
    request.listCommandItems.mockResolvedValue({
      lists: [
        {
          pluginId: 'org.example.ink',
          command: 'ink.proofread',
          items: [{ ...ITEM, id: 'org.example.ears/ears', title: 'transcript (live)' }],
          error: WIRE_ERROR_CODE.UNSPECIFIED,
          message: '',
        },
        {
          pluginId: 'md.numen.pages',
          command: 'convert',
          items: [],
          error: WIRE_ERROR_CODE.INTERNAL,
          message: 'talks/a.mp3 is not in the vault',
        },
      ],
    })

    expect(
      await listDeclaredItemLists('talks/a.mp3', [
        { pluginId: 'org.example.ink', command: 'ink.proofread' },
        { pluginId: 'md.numen.pages', command: 'convert' },
      ]),
    ).toStrictEqual([
      {
        pluginId: 'org.example.ink',
        command: 'ink.proofread',
        result: { ok: true, value: [{ id: 'org.example.ears/ears', title: 'transcript (live)' }] },
      },
      {
        pluginId: 'md.numen.pages',
        command: 'convert',
        result: { ok: false, error: 'internal error' },
      },
    ])
    expect(request.listCommandItems.mock.lastCall?.[0]).toMatchObject({
      path: 'talks/a.mp3',
      commands: [
        { pluginId: 'org.example.ink', command: 'ink.proofread' },
        { pluginId: 'md.numen.pages', command: 'convert' },
      ],
    })
  })

  it('run the command over the file with the item picked as its itemId', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: '',
      openedPath: '',
    })

    await runDeclaredCommand(proofread, {
      path: 'talks/a.mp3',
      values: {},
      itemId: 'org.example.ears/ears',
    })

    expect(request.runPluginCommand.mock.lastCall?.[0]).toMatchObject({
      pluginId: 'org.example.ink',
      command: 'ink.proofread',
      path: 'talks/a.mp3',
      arguments: {},
      itemId: 'org.example.ears/ears',
    })
  })
})

describe('the handlers of shared commands', () => {
  it('are read with their plugin, command, title, condition and whether the core lists their items', async () => {
    request.listCommands.mockResolvedValue({
      commands: [],
      slots: [],
      handlers: [
        {
          pluginId: 'org.example.ink',
          handler: {
            command: 'app:version.delete',
            title: 'Delete proofread',
            when: "version.kind == 'ink'",
          },
          hasItems: true,
        },
        {
          pluginId: 'org.example.pages',
          handler: { command: 'app:file.createText', title: 'Extract text layer', when: '' },
          hasItems: false,
        },
        {
          pluginId: 'org.example.bare',
          hasItems: false,
        },
      ],
    })

    const { handlers } = await listDeclaredCommands()

    expect(handlers).toStrictEqual([
      {
        pluginId: 'org.example.ink',
        command: 'app:version.delete',
        title: 'Delete proofread',
        when: "version.kind == 'ink'",
        hasItems: true,
      },
      {
        pluginId: 'org.example.pages',
        command: 'app:file.createText',
        title: 'Extract text layer',
        hasItems: false,
      },
      {
        pluginId: 'org.example.bare',
        command: '',
        title: '',
        hasItems: false,
      },
    ])
  })

  it('run in the backend under the full id of the command, with the item picked and the values', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: 'Deleted',
      openedPath: '',
    })

    const outcome = await runDeclaredHandler(
      { pluginId: 'org.example.ink', command: 'app:version.delete' },
      { path: 'talks/a.mp3', values: { reason: 'stale' }, itemId: 'v1' },
    )

    expect(outcome).toStrictEqual({
      ok: true,
      value: { message: 'Deleted', openedPath: '' },
      params: {},
    })
    expect(request.runPluginCommand.mock.lastCall?.[0]).toMatchObject({
      pluginId: 'org.example.ink',
      command: 'app:version.delete',
      path: 'talks/a.mp3',
      arguments: { reason: 'stale' },
      itemId: 'v1',
    })
  })

  it('that did not succeed answer why', async () => {
    request.runPluginCommand.mockResolvedValue({
      error: WIRE_ERROR_CODE.INTERNAL,
      message: 'no such version',
      pluginId: 'org.example.ibis',
    })

    expect(
      await runDeclaredHandler(
        { pluginId: 'org.example.ink', command: 'app:version.delete' },
        { path: 'a.mp3', values: {} },
      ),
    ).toStrictEqual({
      ok: false,
      error: 'no such version',
      params: {},
      pluginId: 'org.example.ibis',
    })
  })
})

describe('the commands the application serves itself', () => {
  afterEach(() => setPluginLocales([], createTranslator))

  it('show a text version with the kind its own plugin declares, in a sentence of the core', async () => {
    const core = JSON.stringify({
      'version.current': '{title}, in use',
      'version.makerAndDate': '{maker} on {date, date, long}',
    })
    setPluginLocales(
      [
        { id: '', locales: { en: core } },
        { id: 'org.example.ears', locales: { en: '{"text.transcript":"Heard words"}' } },
        { id: 'org.example.viewer', locales: { en: '{"text.transcript":"Typed words"}' } },
      ],
      createTranslator,
    )
    const params = { maker: 'Transcription', date: String(Date.UTC(2026, 10, 8, 12)) }
    request.listVersionItems.mockResolvedValue({
      items: [
        {
          id: 'org.example.ears/ears',
          pluginId: 'org.example.ears',
          title: 'version.current',
          detail: 'version.makerAndDate',
          params: { ...params, title: 'text.transcript' },
        },
        {
          id: 'org.example.viewer/edit-1',
          pluginId: 'org.example.viewer',
          title: 'text.transcript',
          detail: 'version.makerAndDate',
          params: { ...params, title: 'text.transcript' },
        },
        {
          id: 'org.example.gone/gone',
          pluginId: 'org.example.gone',
          title: 'version.current',
          detail: 'org.example.gone',
          params: { title: 'transcript', maker: 'org.example.gone' },
        },
      ],
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: '',
    })

    const [list] = await listDeclaredItemLists('talks/a.mp3', [
      { pluginId: '', command: 'app:version.delete' },
    ])

    const detail = 'Transcription on November 8, 2026'
    expect(list?.result).toStrictEqual({
      ok: true,
      value: [
        { id: 'org.example.ears/ears', title: 'Heard words, in use', detail },
        { id: 'org.example.viewer/edit-1', title: 'Typed words', detail },
        {
          id: 'org.example.gone/gone',
          title: 'transcript, in use',
          detail: 'org.example.gone',
        },
      ],
    })
  })

  it('list the text versions of the file through the text versions, with the commands of the plugins', async () => {
    request.listCommandItems.mockResolvedValue({
      lists: [
        {
          pluginId: 'org.example.ink',
          command: 'ink.proofread',
          items: [{ ...ITEM, id: 'org.example.ears/ears', title: 'transcript (live)' }],
          error: WIRE_ERROR_CODE.UNSPECIFIED,
          message: '',
        },
      ],
    })
    request.listVersionItems.mockResolvedValue({
      items: [
        {
          ...ITEM,
          id: 'org.example.viewer/edit-1',
          title: 'transcript',
          detail: 'edited',
        },
      ],
      error: WIRE_ERROR_CODE.UNSPECIFIED,
      message: '',
    })

    const lists = await listDeclaredItemLists('talks/a.mp3', [
      { pluginId: '', command: 'app:version.delete' },
      { pluginId: 'org.example.ink', command: 'ink.proofread' },
    ])

    expect(lists).toStrictEqual([
      {
        pluginId: '',
        command: 'app:version.delete',
        result: {
          ok: true,
          value: [{ id: 'org.example.viewer/edit-1', title: 'transcript', detail: 'edited' }],
        },
      },
      {
        pluginId: 'org.example.ink',
        command: 'ink.proofread',
        result: { ok: true, value: [{ id: 'org.example.ears/ears', title: 'transcript (live)' }] },
      },
    ])
    expect(request.listVersionItems.mock.lastCall?.[0]).toMatchObject({ path: 'talks/a.mp3' })
    expect(request.listCommandItems.mock.lastCall?.[0]).toMatchObject({
      commands: [{ pluginId: 'org.example.ink', command: 'ink.proofread' }],
    })
  })

  it('send no request to the commands of the plugins where they name none', async () => {
    request.listCommandItems.mockClear()
    request.listVersionItems.mockResolvedValue({
      items: [],
      error: WIRE_ERROR_CODE.INTERNAL,
      message: 'talks/a.mp3 is not in the vault',
    })

    expect(
      await listDeclaredItemLists('talks/a.mp3', [{ pluginId: '', command: 'app:version.delete' }]),
    ).toStrictEqual([
      {
        pluginId: '',
        command: 'app:version.delete',
        result: { ok: false, error: 'internal error' },
      },
    ])
    expect(request.listCommandItems).not.toHaveBeenCalled()
  })

  it('delete the version picked through the text versions', async () => {
    request.runPluginCommand.mockClear()
    request.deleteVersion.mockResolvedValue({ error: WIRE_ERROR_CODE.UNSPECIFIED, message: '' })

    const outcome = await runDeclaredHandler(
      { pluginId: '', command: 'app:version.delete' },
      { path: 'talks/a.mp3', values: {}, itemId: 'org.example.viewer/edit-1' },
    )

    expect(outcome).toStrictEqual({
      ok: true,
      value: { message: '', openedPath: '' },
      params: {},
    })
    expect(request.deleteVersion.mock.lastCall?.[0]).toMatchObject({
      path: 'talks/a.mp3',
      versionId: 'org.example.viewer/edit-1',
    })
    expect(request.runPluginCommand).not.toHaveBeenCalled()
  })
})

describe('the keybindings of the plugins', () => {
  it('are read with their plugin, key, command, values and condition, and none where the core lists none', async () => {
    request.listCommands.mockResolvedValue({
      commands: [],
      slots: [],
      keybindings: [
        {
          pluginId: 'org.example.ink',
          keybinding: { key: 'mod+shift+i', command: 'ink.open', values: {}, when: '' },
        },
        {
          pluginId: 'org.example.ink',
          keybinding: {
            key: 'g',
            command: 'app:file.open',
            values: { placement: 'split' },
            when: '!window.isFieldFocused',
          },
        },
        { pluginId: 'org.example.bare' },
      ],
    })

    const { keybindings } = await listDeclaredCommands()

    expect(keybindings).toStrictEqual([
      { pluginId: 'org.example.ink', key: 'mod+shift+i', command: 'ink.open' },
      {
        pluginId: 'org.example.ink',
        key: 'g',
        command: 'app:file.open',
        values: { placement: 'split' },
        when: '!window.isFieldFocused',
      },
      { pluginId: 'org.example.bare', key: '', command: '' },
    ])

    request.listCommands.mockResolvedValue({ commands: [], slots: [] })
    expect((await listDeclaredCommands()).keybindings).toStrictEqual([])
  })
})
