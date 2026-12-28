/**
 * Palette step requests and the active step's rendering, without a window.
 *
 * Covered: a tab holding a non-note is offered no note actions, and a
 * destructive action is reached only by typing the note's name.
 */
import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { getCommandKeyChord } from '@numen/workbench'
import { runSupport } from './runSupport'
import type { StepGroup } from '@/shared/model/command'
import type { NoteLookup, PaletteLists } from '../../types'
import type { Command } from '@/entities/command'
import { type CommandTarget, type RunSupport } from '@/shared/model/command'
import { createCommandPalette, type Commands } from './palette'
import type { VaultList, Vault } from '@/entities/vault'
import type { NameMatch } from '../search/search'
import { t } from '@/shared/lib/t'
import { createAppCommands } from '@/testing/appCommands'

function rethrow(error: unknown): never {
  throw error
}

function chooseRow(commands: Commands, which: number | string = 0) {
  const items = commands.view.groups.value.flatMap((group) => group.items)
  const row = typeof which === 'number' ? items[which] : items.find((one) => one.id === which)
  return commands.palette.chooseItem(row?.id ?? String(which), row?.actions?.[0]?.id ?? '')
}

const front = (override: Partial<CommandTarget> = {}): CommandTarget => ({
  tab: 'tab',
  kind: 'note',
  path: 'physics/Ontology.md',
  title: 'Ontology',
  file: '',
  vault: { id: 'physics', name: 'Physics' },
  isReady: true,
  ...override,
})

const name = (
  path: string,
  title: string,
  heading = '',
  type: NameMatch['type'] = 'note',
): NameMatch => ({
  path,
  title,
  heading,
  line: heading ? 4 : -1,
  at: [{ start: 0, end: 1 }],
  type,
  ...(type === 'note' ? {} : { tabKind: type }),
})

const vault = (id: string, name: string, isMissing = false): Vault => ({
  id,
  name,
  path: `/vaults/${name}`,
  isMissing: isMissing,
  isReadOnly: false,
})

const installation = (...vaults: readonly Vault[]): VaultList => ({
  vaults,
  showing: 'physics',
})

const createLookup = () => {
  const titles = ref<Record<string, string>>({ 'physics/Ontology.md': 'Ontology' })
  const tabs = ref<Record<string, string>>({})
  const knows: NoteLookup = {
    getTitle: (path) => titles.value[path] ?? '',
    getTabAt: (path) => tabs.value[path] ?? null,
  }
  return {
    knows,
    /** The note filed at a name is now filed at another, under another name. */
    moveNote: (from: string, to: string, title: string) => {
      titles.value = { ...titles.value, [to]: title }
      delete titles.value[from]
      const was = tabs.value[from]
      if (was) tabs.value = { [to]: was }
    },
    /** A tab of the window holds the note filed at a name. */
    openNote: (path: string, tab: string) => {
      tabs.value = { ...tabs.value, [path]: tab }
    },
  }
}

const THEME_ID = 'setting:app:appearance.theme'

const MODE_ID = 'setting:app:appearance.mode'

const THEME_TEXT = 'Theme'

const MODE_TEXT = 'Light or dark'

/** The commands of two settings, as the adapter of the settings offers them beside the table. */
const SETTING_COMMANDS: readonly Command[] = [
  { id: THEME_ID, text: THEME_TEXT, group: 'settings', input: 'items', isAvailable: () => true },
  { id: MODE_ID, text: MODE_TEXT, group: 'settings', input: 'items', isAvailable: () => true },
]

const createLists = (commandLists: Record<string, readonly StepGroup[]>) => {
  const lists = ref(commandLists)
  const displayedItems: string[] = []
  const paletteLists: PaletteLists = {
    getStepGroups: (command) => lists.value[command] ?? [],
    applyItemPreview: (command, item) => {
      displayedItems.push(`${command} ${item}`)
    },
  }
  return { paletteLists, lists, displayedLists: displayedItems }
}

const createPalette = (
  override: Partial<CommandTarget> = {},
  found: readonly NameMatch[] = [],
  entries: Record<string, readonly StepGroup[]> = {},
  items: VaultList = installation(vault('physics', 'Physics')),
  runs: RunSupport = runSupport(),
) => {
  const activeTarget = ref(front(override))
  const request: string[] = []
  const core = {
    searchNames: async (query: string) => {
      request.push(query)
      return found
    },
    listVaults: async () => items,
  }
  const window = createLookup()
  const retainedItem = createLists(entries)
  const commands = createCommandPalette({
    core,
    getTarget: () => activeTarget.value,
    knows: window.knows,
    lists: retainedItem.paletteLists,
    runs,
    wait: vi.fn(() => Promise.resolve()),
    getCommands: () => [
      ...createAppCommands(),
      ...(Object.keys(entries).length > 0 ? SETTING_COMMANDS : []),
    ],
  })
  commands.palette.setOpen(true)
  return {
    commands,
    at: activeTarget,
    target: activeTarget,
    requests: request,
    ...window,
    ...retainedItem,
  }
}

const getItemIds = (groups: ReturnType<typeof createPalette>['commands']['view']['groups']) =>
  Object.fromEntries(groups.value.map((group) => [group.id, group.items.map((item) => item.id)]))

describe('the commands as they open', () => {
  it('offers everything that can be done to what is in front, with nothing typed', () => {
    const { commands } = createPalette()

    expect(getItemIds(commands.view.groups)).toStrictEqual({
      file: ['app:version.delete'],
      note: [
        'app:file.open',
        'app:note.createChild',
        'app:note.createParent',
        'app:note.createJump',
        'app:note.rename',
        'app:file.remove',
        'app:file.copyPath',
      ],
      window: [
        'app:note.create',
        'app:folder.create',
        'app:tab.close',
        'app:vault.search',
        'app:tab.detach',
      ],
      settings: ['app:settings.open'],
      vault: [
        'app:file.open#note',
        'app:vault.open',
        'app:vault.create',
        'app:vault.rename',
        'app:vault.remove',
        'app:vault.erase',
        'app:trash.empty',
      ],
    })
  })

  it('draws the command reached by Shift and Enter on the row that names it', () => {
    const { commands } = createPalette()
    const items = commands.view.groups.value[0]?.items ?? []

    expect(
      items.find((item) => item.id === 'app:file.open')?.actions?.map((one) => one.id),
    ).toStrictEqual(['app:file.open', 'app:file.open#beside'])
    expect(
      items.find((item) => item.id === 'app:file.remove')?.actions?.map((one) => one.id),
    ).toStrictEqual(['app:file.remove'])
  })

  it('says which key reaches a command away from the palette', () => {
    const { commands } = createPalette()
    const window = commands.view.groups.value.find((group) => group.id === 'window')?.items ?? []

    expect(window.find((item) => item.id === 'app:vault.search')?.keys).toStrictEqual(
      getCommandKeyChord(navigator.userAgent),
    )
  })

  it('writes nothing under a command that its whole group is over', () => {
    const { commands } = createPalette()

    for (const item of commands.view.groups.value[0]?.items ?? [])
      expect(item.detail).toBeUndefined()
  })

  it('keeps the commands the words typed leave, and lights where they match', () => {
    const { commands } = createPalette()

    commands.palette.setTyped('child').catch(rethrow)

    expect(getItemIds(commands.view.groups)).toStrictEqual({ note: ['app:note.createChild'] })
    expect(commands.view.groups.value[0]?.items[0]?.at).toStrictEqual([{ start: 7, end: 12 }])
  })
})

describe('what is in front', () => {
  it('offers nothing over a note when a document is in front', () => {
    const { commands } = createPalette({ kind: 'document', path: '', title: '' })

    expect(getItemIds(commands.view.groups).note).toBeUndefined()
  })

  it('offers nothing over a note when the tab in front is of no kind', () => {
    const { commands } = createPalette({ kind: null, path: '', title: '' })

    expect(getItemIds(commands.view.groups).note).toBeUndefined()
  })

  it('offers nothing over a note when the plex is standing nowhere', () => {
    const { commands } = createPalette({ kind: 'plex', path: '', title: '' })

    expect(getItemIds(commands.view.groups).note).toBeUndefined()
  })

  /** A vault that cannot be opened must still be possible to leave. */
  it('says the vault could not be opened, and offers nothing over the note', () => {
    const { commands } = createPalette({ isReady: false })

    expect(getItemIds(commands.view.groups)).toStrictEqual({
      file: ['app:version.delete'],
      window: ['app:tab.close', 'app:vault.search', 'app:tab.detach'],
      settings: ['app:settings.open'],
      vault: [
        'app:vault.open',
        'app:vault.create',
        'app:vault.rename',
        'app:vault.remove',
        'app:vault.erase',
      ],
    })
    expect(commands.view.groups.value.some((g) => g.id === 'note')).toBe(false)
  })

  it('offers no close where the window holds no tab at all', () => {
    const { commands } = createPalette({ tab: '' })

    expect(getItemIds(commands.view.groups).window).not.toContain('app:tab.close')
  })

  it('follows what the person is looking at while it is open', () => {
    const { commands, target: activeTarget } = createPalette()

    activeTarget.value = front({ kind: 'document', path: '', title: '' })

    expect(getItemIds(commands.view.groups).note).toBeUndefined()
  })
})

describe('a command that needs nothing', () => {
  it('is carried out the moment it is chosen, over the note in front', () => {
    const { commands } = createPalette()

    expect(commands.palette.chooseItem('app:file.open', 'app:file.open')).toStrictEqual({
      id: 'app:file.open',
      target: {
        path: 'physics/Ontology.md',
        vault: { id: 'physics', name: 'Physics' },
        title: 'Ontology',
        file: '',
        others: [],
        kind: 'note',
        tab: 'tab',
      },
      note: null,
      name: '',
    })
  })

  it('carries the identity of the tab holding the note it is over', () => {
    const { commands, openNote } = createPalette()
    openNote('physics/Ontology.md', 'active')

    expect(commands.palette.chooseItem('app:file.open', 'app:file.open')?.note).toBe('active')
  })

  it('is the second one where Shift and Enter reached it', () => {
    const { commands } = createPalette()

    expect(commands.palette.chooseItem('app:file.open', 'app:file.open#beside')).toMatchObject({
      id: 'app:file.open',
      values: { placement: 'split' },
    })
  })

  it('is nothing where what is in front does not offer it', () => {
    const { commands } = createPalette({ kind: 'document', path: '', title: '' })

    expect(commands.palette.chooseItem('app:file.open', 'app:file.open')).toBeNull()
  })
})

describe('the command that makes a note, run over a folder', () => {
  const folder = (override: Partial<CommandTarget> = {}) =>
    front({ path: 'physics', file: 'physics', isFolder: true, kind: null, ...override })

  it('starts without a name where a caller named the folder', () => {
    const { commands } = createPalette()

    const started = commands.palette.startCommand(
      'app:note.create',
      folder({ isTargetNamed: true }),
    )

    expect(started).toMatchObject({
      id: 'app:note.create',
      target: {
        path: 'physics',
        isFolder: true,
      },
      name: '',
    })
  })

  it('asks for a name where no caller named the folder', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:note.create', folder())).toBeNull()
    expect(commands.view.groups.value.map((group) => group.id)).toStrictEqual(['naming'])
  })

  it('asks for a name over a note a caller named', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.startCommand('app:note.create', front({ isTargetNamed: true })),
    ).toBeNull()
  })

  it('starts the command that makes a folder without a name where a caller named the folder', () => {
    const { commands } = createPalette()

    const started = commands.palette.startCommand(
      'app:folder.create',
      folder({ isTargetNamed: true }),
    )

    expect(started).toMatchObject({
      id: 'app:folder.create',
      target: {
        path: 'physics',
        isFolder: true,
      },
      name: '',
    })
  })

  it('asks for the path of a folder where no caller named the folder', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:folder.create', folder())).toBeNull()
    expect(commands.view.groups.value.map((group) => group.id)).toStrictEqual(['naming'])
  })

  it('asks for a name in a command of another kind over a folder a caller named', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.startCommand('app:note.rename', folder({ isTargetNamed: true })),
    ).toBeNull()
  })
})

describe('a command that asks for a name', () => {
  it('relies on a step of its own, and says which step it is', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:note.createChild', front())).toBeNull()
    expect(commands.navigation.crumb.value).toBe(t('commands.createChildNote'))
    expect(commands.view.groups.value.map((group) => group.id)).toStrictEqual(['naming'])
  })

  it('offers what was typed as the name, and nothing before anything is', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())

    expect(commands.view.groups.value[0]?.items).toStrictEqual([])

    commands.palette.setTyped('  Entropy  ').catch(rethrow)

    expect(commands.view.groups.value[0]?.items[0]?.title).toBe('Name it “Entropy”')
  })

  it('carries the name to the note it was requested over', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())
    commands.palette.setTyped('Entropy').catch(rethrow)

    expect(chooseRow(commands)).toStrictEqual({
      id: 'app:note.createChild',
      target: {
        path: 'physics/Ontology.md',
        vault: { id: 'physics', name: 'Physics' },
        title: 'Ontology',
        file: '',
        others: [],
        kind: 'note',
        tab: 'tab',
      },
      note: null,
      name: 'Entropy',
    })
  })

  it('is nothing while nothing has been typed', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())

    expect(chooseRow(commands)).toBeNull()
  })

  it('puts the title the note has now in the field, for a change of title', () => {
    const { commands } = createPalette()

    commands.palette.startCommand('app:note.rename', front())

    expect(commands.palette.typed.value).toBe('Ontology')
  })
})

/** The note moves to the vault's .trash folder. */
describe('removing a note', () => {
  it('is carried out the moment it is requested for, over the note in front', () => {
    const { commands } = createPalette()

    const invocation = commands.palette.startCommand('app:file.remove', front())

    expect(invocation?.id).toBe('app:file.remove')
    expect(invocation?.target.path).toBe('physics/Ontology.md')
  })

  it('carries every file it was over into the invocation', () => {
    const { commands } = createPalette()
    const others = ['physics/Heat.pdf']

    expect(
      commands.palette.startCommand('app:file.remove', front({ others }))?.target.others,
    ).toStrictEqual(others)
  })

  it('carries the tab holding it, so the invocation reaches it wherever it went', () => {
    const { commands, openNote } = createPalette()
    openNote('physics/Ontology.md', 'active')

    expect(commands.palette.startCommand('app:file.remove', front())?.note).toBe('active')
  })

  it('leaves the palette on the commands, having nothing to ask', () => {
    const { commands } = createPalette()

    commands.palette.startCommand('app:file.remove', front())

    expect(commands.view.groups.value.map((group) => group.id)).toStrictEqual([
      'note',
      'file',
      'window',
      'settings',
      'vault',
    ])
  })
})

/**
 * The vault changes while a step is active. A step targets the note the user
 * named, and the note's path differs from the original.
 */
describe('a note that moves under an open step', () => {
  it('is renamed where it now is, and never at the name it left', () => {
    const { commands, moveNote } = createPalette()
    commands.palette.startCommand('app:note.rename', front())
    moveNote('physics/Ontology.md', 'physics/Being.md', 'Being')
    commands.navigation.applyRenames([{ from: 'physics/Ontology.md', to: 'physics/Being.md' }])

    commands.palette.setTyped('Substance').catch(rethrow)

    expect(chooseRow(commands)?.target.path).toBe('physics/Being.md')
  })

  it('carries the tab holding it, so the invocation reaches it wherever it went', () => {
    const { commands, openNote } = createPalette()
    openNote('physics/Ontology.md', 'active')
    commands.palette.startCommand('app:note.rename', front())

    commands.palette.setTyped('Substance').catch(rethrow)

    expect(chooseRow(commands)?.note).toBe('active')
  })

  it('leaves a step over another note at its current position', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.rename', front())

    commands.navigation.applyRenames([{ from: 'Elsewhere.md', to: 'Moved.md' }])

    commands.palette.setTyped('Substance').catch(rethrow)

    expect(chooseRow(commands)?.target.path).toBe('physics/Ontology.md')
  })
})

describe('a command that was not offered over what it was requested over', () => {
  it('says the vault could not be opened', () => {
    const { commands } = createPalette({ isReady: false })

    expect(commands.palette.getObjection('app:file.remove', front({ isReady: false }))).toBe(
      t('palette.noVault'),
    )
  })

  it('says nothing in front is a note', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.getObjection(
        'app:file.remove',
        front({ kind: 'document', path: '', title: '' }),
      ),
    ).toBe(t('palette.noNote'))
  })

  it('says nothing at all about one that was taken up', () => {
    const { commands } = createPalette()

    expect(commands.palette.getObjection('app:file.remove', front())).toBe('')
    expect(commands.palette.getObjection('nothing of the sort', front())).toBe('')
  })
})

describe('a command that asks for a note', () => {
  it('asks the vault for the names that match, and draws each note once', async () => {
    const { commands, requests } = createPalette({}, [
      name('physics/Entropy.md', 'Entropy'),
      name('physics/Entropy.md', 'Entropy', 'What it counts'),
      name('Order.md', 'Order'),
    ])
    commands.palette.startCommand('app:file.open#note', front())

    await commands.palette.setTyped('en')

    expect(requests).toStrictEqual(['en'])
    expect(commands.view.groups.value[0]?.items.map((item) => item.id)).toStrictEqual([
      'physics/Entropy.md',
      'Order.md',
    ])
  })

  it('carries the note that was picked, not the one that was in front', async () => {
    const { commands } = createPalette({}, [name('physics/Entropy.md', 'Entropy')])
    commands.palette.startCommand('app:file.open#note', front())
    await commands.palette.setTyped('en')

    expect(chooseRow(commands, 'physics/Entropy.md')).toStrictEqual({
      id: 'app:file.open',
      target: {
        path: 'physics/Entropy.md',
        vault: { id: 'physics', name: 'Physics' },
        title: 'Entropy',
        file: '',
        others: [],
        kind: 'note',
        tab: 'tab',
      },
      note: null,
      name: '',
    })
  })

  it('says the vault could not answer, in the window’s own words', async () => {
    vi.spyOn(console, 'error').mockImplementation(vi.fn())
    const activeTarget = ref(front())
    const commands = createCommandPalette({
      core: {
        searchNames: async () => Promise.reject(new Error('no model is set')),
        listVaults: async () => installation(),
      },
      getTarget: () => activeTarget.value,
      knows: { getTitle: () => '', getTabAt: () => null },
      lists: { getStepGroups: () => [], applyItemPreview: vi.fn() },
      runs: runSupport(),
      wait: vi.fn(() => Promise.resolve()),
      getCommands: createAppCommands,
    })
    commands.palette.setOpen(true)
    commands.palette.startCommand('app:file.open#note', front())

    await commands.palette.setTyped('en')

    expect(commands.view.groups.value[0]?.silence).toBe(t('palette.searchFailed'))
  })
})
