import { describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import type { HandlerDeclaration, PluginHost, PluginPaletteCommand } from '@numen/plugin-host'
import { createNamedIcon } from '@numen/ui'
import {
  createCommandRegistry,
  type CommandDeps,
  type CommandTarget,
  type RunSupport,
} from '@/shared/model/command'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { createCommandNoteReader, usePluginCommands } from './usePluginCommands'

/** The kinds of files, over a core that answers none. */
const { getFileKinds } = createAnsweredApi({}).vault.file
const RUNS: RunSupport = { canRun: () => true, reportCannotRun: () => undefined }

describe('the palette entry of a command a plugin declares', () => {
  it('lists a shortcut candidate without asking the plugin to start', () => {
    const host = {
      commands: {
        hasCommandItems: vi.fn(),
        getPaletteCommands: () => [{ id: 'md.tree:tree.open', title: 'Open file tree' }],
      },
    } as unknown as PluginHost
    const commands = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      host,
    )
    expect(commands.getShortcutEntries().map((one) => one.id)).toEqual(['md.tree:tree.open'])
    expect(host.commands.hasCommandItems).not.toHaveBeenCalled()
  })

  it('is drawn with the icon the manifest names', () => {
    const host = {
      commands: {
        hasCommandItems: () => false,
        getPaletteCommands: () => [
          { id: 'md.tree:tree.open', title: 'Open file tree', icon: 'folder-tree' },
        ],
      },
      keybindings: { getKeyFor: () => undefined },
    } as unknown as PluginHost

    const [entry] = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      host,
    ).getPaletteEntries()

    expect(entry?.icon).toBe(createNamedIcon('folder-tree'))
  })
})

describe('the palette entry of a command a plugin registers with a confirmation declared', () => {
  const answers = {
    keeps: 'Keep',
    retainedNotice: 'Nothing changes',
    action: 'Delete',
    detail: 'From',
  }
  const entryOf = (hasItems: boolean) => {
    const host = {
      commands: {
        hasCommandItems: () => hasItems,
        getPaletteCommands: () => [{ id: 'md.tags:tags.delete', title: 'Delete tag', answers }],
      },
      keybindings: { getKeyFor: () => undefined },
    } as unknown as PluginHost
    return usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      host,
    ).getPaletteEntries()[0]
  }

  it('asks it after the item picked where the command has items', () => {
    const entry = entryOf(true)

    expect([entry?.input, entry?.next, entry?.answers]).toStrictEqual([
      'items',
      'confirmation',
      answers,
    ])
  })

  it('asks it first where the command has none', () => {
    const entry = entryOf(false)

    expect([entry?.input, entry?.next, entry?.answers]).toStrictEqual([
      'confirmation',
      undefined,
      answers,
    ])
  })
})

describe('the palette group of a command a plugin declares', () => {
  const groupOf = (when: string) => {
    const host = {
      commands: {
        hasCommandItems: () => false,
        getPaletteCommands: () => [{ id: 'md.tree:tree.open', title: 'Open', when }],
      },
      keybindings: { getKeyFor: () => undefined },
    } as unknown as PluginHost
    return usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      host,
    ).getPaletteEntries()[0]?.group
  }

  it('is over the file for a condition on the target, as before its frontend starts', () => {
    expect(groupOf('target.isFolder')).toBe('file')
  })

  it('is over the window for a condition that reads no target', () => {
    expect(groupOf('window.isVaultOpen')).toBe('window')
  })
})

describe('the palette entry of a command a plugin declares with a Shift shortcut', () => {
  it('is drawn with the keystroke holding Shift that the manifest names, offers welcome ways, and runs registered commands', async () => {
    const shortcuts: Record<string, string> = {
      'md.agent:chat.open': 'mod+shift+a',
      'md.graph:graph.open': 'mod+shift+x',
    }
    const executeCommand = vi.fn(async () => true)
    const paletteList = ref<PluginPaletteCommand[]>([
      { id: 'md.agent:chat.open', title: 'Open agent chat' },
      { id: 'md.graph:graph.open', title: 'Open plex graph', when: 'target.isNote' },
      { id: 'md.items:pick', title: 'Pick item' },
    ])
    const host = {
      commands: {
        hasCommandItems: (id: string) => id === 'md.items:pick',
        getPaletteCommands: () => paletteList.value,
        executeCommand,
      },
      keybindings: { getKeyFor: (id: string) => shortcuts[id] },
    } as unknown as PluginHost

    const registry = createCommandRegistry()
    const pluginCommands = usePluginCommands(
      registry,
      createCommandNoteReader({ readFileKinds: async () => new Map() }),
      host,
    )
    const entries = pluginCommands.getPaletteEntries()

    expect(entries.map((one) => [one.keys?.letter, one.keys?.icons.includes('shift')])).toEqual([
      ['A', true],
      ['X', true],
      [undefined, undefined],
    ])
    expect(entries[2]?.input).toBe('items')
    const noteTarget = {
      path: 'a.md',
      file: 'a.md',
      isReady: true,
      tab: '',
      vault: { id: 'v', name: 'V' },
    } as CommandTarget
    const pdfTarget = {
      path: 'a.pdf',
      file: 'a.pdf',
      isReady: true,
      tab: '',
      vault: { id: 'v', name: 'V' },
    } as CommandTarget
    expect(entries[1]?.isAvailable(noteTarget, RUNS)).toBe(true)
    expect(entries[1]?.isAvailable(pdfTarget, RUNS)).toBe(false)

    expect(pluginCommands.pluginWays.value).toMatchObject([
      { id: 'md.agent:chat.open', text: 'Open agent chat' },
    ])

    const deps = {} as CommandDeps
    const invocationTarget = {
      path: 'a.md',
      file: 'a.md',
      title: 'a',
      isFolder: false,
      others: [],
      tab: 'tab-1',
      vault: { id: 'v', name: 'V' },
      kind: null,
    }
    await registry.get('md.agent:chat.open')?.(
      { id: 'md.agent:chat.open', target: invocationTarget, note: null, name: '' },
      deps,
    )
    await registry.get('md.agent:chat.open')?.(
      {
        id: 'md.agent:chat.open',
        target: invocationTarget,
        note: null,
        name: '',
        values: { prompt: 'hi' },
      },
      deps,
    )
    await registry.get('md.items:pick')?.(
      { id: 'md.items:pick', target: invocationTarget, note: null, name: 'item-1' },
      deps,
    )

    expect(executeCommand).toHaveBeenNthCalledWith(
      1,
      'md.agent:chat.open',
      expect.objectContaining({ path: 'a.md' }),
    )
    expect(executeCommand).toHaveBeenNthCalledWith(
      2,
      'md.agent:chat.open',
      expect.objectContaining({ path: 'a.md' }),
      { values: { prompt: 'hi' } },
    )
    expect(executeCommand).toHaveBeenNthCalledWith(
      3,
      'md.items:pick',
      expect.objectContaining({ path: 'a.md' }),
      { itemId: 'item-1' },
    )

    paletteList.value = []
    await nextTick()
    expect(registry.get('md.agent:chat.open')).toBeUndefined()
  })

  it('returns empty plugin entries and welcome ways when no pluginHost is provided', () => {
    const withoutHost = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      undefined,
    )

    expect(withoutHost.getPaletteEntries()).toStrictEqual([])
    expect(withoutHost.pluginWays.value).toStrictEqual([])
  })
})

const HANDLER: HandlerDeclaration = {
  pluginId: 'md.pages',
  command: 'app:file.createText',
  title: 'Extract text layer',
  hasItems: false,
}

const createSharedHost = () =>
  ({
    commands: {
      hasCommandItems: () => true,
      getPaletteCommands: () => [],
      executeCommand: vi.fn(async () => true),
    },
  }) as unknown as PluginHost

describe('a shared command in the palette', () => {
  it('is an entry with a pick list while a plugin handles it, and none otherwise', () => {
    const handled = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      createSharedHost(),
      { getHandlers: () => [HANDLER] },
    )
    const unhandled = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      createSharedHost(),
      { getHandlers: () => [] },
    )

    expect(handled.getPaletteEntries()).toMatchObject([
      { id: 'app:file.createText', text: 'Create text', input: 'items', group: 'note' },
    ])
    expect(unhandled.getPaletteEntries()).toStrictEqual([])
  })

  it('is available over a file and not over the window alone', () => {
    const [entry] = usePluginCommands(
      createCommandRegistry(),
      createCommandNoteReader({ readFileKinds: getFileKinds }),
      createSharedHost(),
      { getHandlers: () => [HANDLER] },
    ).getPaletteEntries()
    const target = { path: 'scan.pdf', file: 'scan.pdf', isReady: true } as CommandTarget

    expect(entry?.isAvailable(target, RUNS)).toBe(true)
    expect(entry?.isAvailable({ ...target, path: '' }, RUNS)).toBe(true)
    expect(entry?.isAvailable({ ...target, file: '' }, RUNS)).toBe(true)
    expect(entry?.isAvailable({ ...target, path: '', file: '' }, RUNS)).toBe(false)
  })
})
