import { describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { runSupport } from './runSupport'
import type { StepGroup } from '@/shared/model/command'
import type { NoteLookup, PaletteLists } from '../../types'
import type { Command } from '@/entities/command'
import { type CommandTarget, type RunSupport } from '@/shared/model/command'
import { createCommandPalette, type Commands } from './palette'
import type { VaultList, Vault } from '@/entities/vault'
import type { NameMatch } from '../search/search'
import { WORDS as windowWords } from '@/shared/ui/words'
import { PALETTE_WORDS } from '../../words'
import { createAppCommands } from '@/testing/appCommands'

const words = { ...windowWords, ...PALETTE_WORDS }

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
    words,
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

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

const getItemIds = (groups: ReturnType<typeof createPalette>['commands']['view']['groups']) =>
  Object.fromEntries(groups.value.map((group) => [group.id, group.items.map((item) => item.id)]))

const getEmptyMessage = (
  groups: ReturnType<typeof createPalette>['commands']['view']['groups'],
  id: string,
) => groups.value.find((group) => group.id === id)?.silence

describe('what a step draws', () => {
  it('lists each found note by title, highlights name matches and falls back to the file name', async () => {
    const { commands } = createPalette({}, [
      name('physics/Entropy.md', 'Entropy'),
      name('physics/Heat.md', 'Heat', 'What it counts'),
      name('Untitled.md', ''),
    ])
    commands.palette.startCommand('app:file.open#note', front())

    await commands.palette.setTyped('en')

    expect(commands.view.groups.value[0]?.id).toBe('picking')
    expect(commands.view.groups.value[0]?.items).toStrictEqual([
      {
        id: 'physics/Entropy.md',
        title: 'Entropy',
        at: [{ start: 0, end: 1 }],
        actions: [{ id: expect.any(String), text: words.travel }],
      },
      {
        id: 'physics/Heat.md',
        title: 'Heat',
        actions: [{ id: expect.any(String), text: words.travel }],
      },
      {
        id: 'Untitled.md',
        title: 'Untitled.md',
        at: [{ start: 0, end: 1 }],
        actions: [{ id: expect.any(String), text: words.travel }],
      },
    ])
  })

  it('says which tab kind opens each note found, and nothing of a note it did not find', async () => {
    const { commands } = createPalette({}, [
      name('physics/Entropy.md', 'Entropy', '', 'sample'),
      name('physics/Heat.md', 'Heat', '', 'form'),
    ])
    commands.palette.startCommand('app:file.open#note', front())

    await commands.palette.setTyped('en')

    expect(commands.view.findTabKind('physics/Heat.md')).toBe('form')
    expect(commands.view.findTabKind('physics/Entropy.md')).toBe('sample')
    expect(commands.view.findTabKind('Order.md')).toBeNull()
  })

  it('asks for a note where only spaces are typed', async () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:file.open#note', front())

    await commands.palette.setTyped('   ')

    expect(getEmptyMessage(commands.view.groups, 'picking')).toBe(words.typeNote)
  })

  it('confirms under the answer each row gives, filtered by the words typed around spaces', async () => {
    const { commands } = createPalette(
      {},
      [],
      {},
      installation(vault('physics', 'Physics'), vault('heat', 'Heat')),
    )
    commands.palette.startCommand('app:vault.remove', front())
    await settle()
    chooseRow(commands, 'heat')

    expect(
      commands.view.groups.value[0]?.items.map((item) =>
        (item.actions ?? []).map((action) => action.text),
      ),
    ).toStrictEqual([[words.keepsVault], [words.removeVaultAction]])

    commands.palette.setTyped('  remo  ').catch(rethrow)

    expect(commands.view.groups.value[0]?.items.map((item) => item.title)).toStrictEqual([
      'Remove “Heat”',
    ])
  })
})

describe('a row of a list the window holds', () => {
  const THEMES: readonly StepGroup[] = [
    {
      id: 'shipping',
      title: 'Built-in',
      items: [
        { id: 'preset:numen', title: 'numen', detail: 'Current' },
        { id: 'preset:dracula', title: 'dracula' },
      ],
    },
  ]

  it('is lit nowhere while nothing is typed', () => {
    const { commands } = createPalette({}, [], { [THEME_ID]: THEMES })
    commands.palette.startCommand(THEME_ID, front())

    expect(commands.view.groups.value[0]?.items).toStrictEqual([
      {
        id: 'preset:numen',
        title: 'numen',
        detail: 'Current',
        actions: [{ id: expect.any(String), text: words.chooses }],
      },
      {
        id: 'preset:dracula',
        title: 'dracula',
        actions: [{ id: expect.any(String), text: words.chooses }],
      },
    ])
  })

  it('is lit from its first letter where the words typed begin it', async () => {
    const { commands } = createPalette({}, [], { [THEME_ID]: THEMES })
    commands.palette.startCommand(THEME_ID, front())

    await commands.palette.setTyped('num')

    expect(commands.view.groups.value[0]?.items.map((item) => item.at)).toStrictEqual([
      [{ start: 0, end: 3 }],
    ])
  })

  it('is kept by the words typed around spaces', async () => {
    const { commands } = createPalette({}, [], { [THEME_ID]: THEMES })
    commands.palette.startCommand(THEME_ID, front())

    await commands.palette.setTyped('  rac  ')

    expect(commands.view.groups.value[0]?.items.map((item) => item.at)).toStrictEqual([
      [{ start: 1, end: 4 }],
    ])
  })
})

describe('the icon of a command', () => {
  it('is the one its declaration gives, and none for a command that gives none', () => {
    const icon = defineComponent({ name: 'GraphIcon', render: () => null })
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => installation(vault('physics', 'Physics')),
      },
      words,
      getTarget: () => front(),
      knows: createLookup().knows,
      lists: createLists({}).paletteLists,
      runs: runSupport(),
      wait: vi.fn(() => Promise.resolve()),
      getCommands: () => [
        ...createAppCommands(),
        {
          id: 'org.example.sample:graph.run',
          text: 'New graph',
          icon,
          group: 'window',
          isAvailable: () => true,
        },
      ],
    })

    expect(commands.view.findCommandIcon('org.example.sample:graph.run')).toBe(icon)
    expect(commands.view.findCommandIcon('app:file.open#document')).toBeNull()
  })
})

describe('runSupport, arguments steps, and palette shortcuts', () => {
  it('starts a hidden command given values', () => {
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => installation(vault('physics', 'Physics')),
      },
      words,
      getTarget: () => front(),
      knows: createLookup().knows,
      lists: createLists({}).paletteLists,
      runs: runSupport(),
      getCommands: () => [
        { id: 'app:test.reveal', text: 'Reveal', group: 'note', isAvailable: () => false },
      ],
    })

    expect(commands.palette.startCommand('app:test.reveal', front())).toBeNull()
    expect(commands.palette.startCommand('app:test.reveal', front(), undefined, {})).toBeNull()
    expect(
      commands.palette.startCommand('app:test.reveal', front(), undefined, { kind: 'plex' }),
    ).toMatchObject({ id: 'app:test.reveal' })
  })

  it('tracks unsupported runs in runSupport', () => {
    const runs = runSupport()
    expect(runs.canRun('ocr')).toBe(true)
    runs.reportCannotRun('ocr')
    expect(runs.canRun('ocr')).toBe(false)
    expect(runs.canRun('other')).toBe(true)
  })

  it('walks through multi-prompt arguments steps and handles commands without prompts', () => {
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => installation(vault('physics', 'Physics')),
      },
      words,
      getTarget: () => front(),
      knows: createLookup().knows,
      lists: createLists({}).paletteLists,
      runs: runSupport(),
      getCommands: () => [
        {
          id: 'org.example.sample:args.run',
          text: 'With args',
          group: 'window',
          input: 'arguments',
          prompts: [
            { name: 'topic', title: 'Topic title', isRequired: true },
            { name: 'detail', title: 'Detail title', isRequired: false },
          ],
          isAvailable: () => true,
        },
        {
          id: 'org.example.sample:noPrompts.run',
          text: 'No prompts',
          group: 'window',
          input: 'arguments',
          isAvailable: () => true,
        },
      ],
    })

    commands.palette.startCommand('org.example.sample:noPrompts.run', front())
    expect(commands.navigation.placeholder.value).toBe(words.typeCommand)
    expect(chooseRow(commands)).toBeNull()
    commands.navigation.leaveStep()

    commands.palette.startCommand('org.example.sample:args.run', front())
    expect(commands.navigation.placeholder.value).toBe('Topic title')
    expect(chooseRow(commands)).toBeNull()

    commands.palette.setTyped('  Quantum  ').catch(rethrow)
    expect(chooseRow(commands)).toBeNull()
    expect(commands.navigation.placeholder.value).toBe('Detail title')

    const result = chooseRow(commands)
    expect(result?.id).toBe('org.example.sample:args.run')
    expect(result?.values).toStrictEqual({ topic: 'Quantum' })
  })

  it('asks only for the arguments the caller did not supply and keeps the supplied ones', () => {
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => installation(vault('physics', 'Physics')),
      },
      words,
      getTarget: () => front(),
      knows: createLookup().knows,
      lists: createLists({}).paletteLists,
      runs: runSupport(),
      getCommands: () => [
        {
          id: 'org.example.sample:args.run',
          text: 'With args',
          group: 'window',
          input: 'arguments',
          prompts: [
            { name: 'topic', title: 'Topic title', isRequired: true },
            { name: 'detail', title: 'Detail title', isRequired: true },
          ],
          isAvailable: () => true,
        },
      ],
    })

    const all = commands.palette.startCommand('org.example.sample:args.run', front(), undefined, {
      topic: 'Quantum',
      detail: 'Spin',
    })
    expect(all?.id).toBe('org.example.sample:args.run')

    commands.palette.setOpen(false)
    commands.palette.startCommand('org.example.sample:args.run', front(), undefined, {
      detail: 'Spin',
    })
    expect(commands.palette.open.value).toBe(true)
    expect(commands.navigation.placeholder.value).toBe('Topic title')
    commands.palette.setTyped('Quantum').catch(rethrow)
    const result = chooseRow(commands)
    expect(result?.values).toStrictEqual({ detail: 'Spin', topic: 'Quantum' })
  })
})

describe('a command started with the text typed for it', () => {
  const NAMING = [
    'app:note.create',
    'app:note.createChild',
    'app:note.createParent',
    'app:note.createJump',
  ] as const

  it.each(NAMING)('runs %s at once under the trimmed text and opens no step', (id) => {
    const { commands } = createPalette()
    const stepBefore = commands.navigation.step.value
    const crumbBefore = commands.navigation.crumb.value

    const invocation = commands.palette.startCommand(id, front(), '  Entropy  ')

    expect(invocation).toMatchObject({ id, name: 'Entropy', target: { kind: 'note', tab: 'tab' } })
    expect(commands.navigation.step.value).toBe(stepBefore)
    expect(commands.navigation.crumb.value).toBe(crumbBefore)
  })

  it('attaches a relation to the note it is started over', () => {
    const { commands } = createPalette()

    for (const id of NAMING.slice(1)) {
      expect(commands.palette.startCommand(id, front(), 'Entropy')?.target.path).toBe(
        'physics/Ontology.md',
      )
    }
  })

  it('follows the tab that holds the note it is started over', () => {
    const { commands, openNote } = createPalette()
    openNote('physics/Ontology.md', 'active')

    expect(commands.palette.startCommand('app:note.createChild', front(), 'Entropy')?.note).toBe(
      'active',
    )
  })

  it('asks for the name as it did where the text typed is empty', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:note.createChild', front(), '')).toBeNull()
    expect(commands.navigation.crumb.value).toBe(words.child)
    commands.navigation.leaveStep()

    expect(
      commands.palette.startCommand('app:note.createChild', front(), undefined, { kind: 'plex' }),
    ).toBeNull()
    expect(commands.navigation.crumb.value).toBe(words.child)
    commands.navigation.leaveStep()

    expect(
      commands.palette.startCommand(
        'app:note.createChild',
        front({ path: '', title: '' }),
        undefined,
        { kind: 'plex' },
      ),
    ).toBeNull()
  })

  it('asks for the name as it did where the text typed is only blank', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:note.createChild', front(), '   ')).toBeNull()
    expect(commands.navigation.crumb.value).toBe(words.child)
  })

  it('runs nothing and opens no step where the command is unavailable', () => {
    const { commands } = createPalette()
    const crumbBefore = commands.navigation.crumb.value

    expect(
      commands.palette.startCommand(
        'app:note.createChild',
        front({ path: '', title: '' }),
        'Entropy',
      ),
    ).toBeNull()
    expect(commands.navigation.crumb.value).toBe(crumbBefore)
  })

  it('runs nothing over a window with no vault ready, and says so', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.startCommand('app:note.create', front({ isReady: false }), 'Entropy'),
    ).toBeNull()
    expect(commands.palette.getObjection('app:note.create', front({ isReady: false }))).toBe(
      words.noVault,
    )
  })

  it('leaves a command that needs no name as it was, with no name', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:file.copyPath', front(), 'Entropy')?.name).toBe('')
  })

  it('still opens the step of a command that asks for a choice', () => {
    const { commands } = createPalette({}, [], {
      [THEME_ID]: [
        { id: 'themes', title: 'Themes', items: [{ id: 'preset:numen', title: 'numen' }] },
      ],
    })

    expect(commands.palette.startCommand(THEME_ID, front(), 'dark')).toBeNull()
    expect(commands.navigation.step.value).not.toBe('')
  })
})

describe('the command that opens a document chosen as a result', () => {
  const createDocument = (override: Partial<CommandTarget> = {}): CommandTarget =>
    front({ tab: '', kind: null, path: '', title: 'Atlas', file: 'library/a.bin', ...override })

  it('starts over a chosen document and carries its file, its title and its selector', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.startCommand(
        'app:file.open#document',
        createDocument({ selector: { page: 3 } }),
      ),
    ).toMatchObject({
      id: 'app:file.open',
      target: {
        path: '',
        file: 'library/a.bin',
        title: 'Atlas',
        selector: { page: 3 },
      },
    })
  })

  it('starts over nothing that is in front, a note, or a window without a vault', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.startCommand(
        'app:file.open#document',
        createDocument({ tab: 'tab', kind: 'reader' }),
      ),
    ).toBeNull()
    expect(
      commands.palette.startCommand(
        'app:file.open#document',
        createDocument({ path: 'a.md', file: 'a.md' }),
      ),
    ).toBeNull()
    expect(
      commands.palette.startCommand('app:file.open#document', createDocument({ isReady: false })),
    ).toBeNull()
    expect(
      commands.palette.startCommand('app:file.open#document', createDocument({ file: '' })),
    ).toBeNull()
  })

  it('says why it did not start, as any command does', () => {
    const { commands } = createPalette()

    expect(
      commands.palette.getObjection(
        'app:file.open#document',
        createDocument({ tab: 'tab', kind: 'reader' }),
      ),
    ).toBe(words.noNote)
    expect(
      commands.palette.getObjection('app:file.open#document', createDocument({ isReady: false })),
    ).toBe(words.noVault)
    expect(commands.palette.getObjection('app:file.open#document', createDocument())).toBe('')
  })

  it('is not in the list of commands over a window holding a document in a tab', () => {
    const { commands } = createPalette({ kind: 'reader', path: '', title: '', file: 'a.pdf' })

    expect(Object.values(getItemIds(commands.view.groups)).flat()).not.toContain(
      'app:file.open#document',
    )
  })
})
