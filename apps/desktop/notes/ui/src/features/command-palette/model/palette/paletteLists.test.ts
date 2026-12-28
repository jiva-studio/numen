import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { Folder } from '@lucide/vue'
import { runSupport } from './runSupport'
import type { StepGroup } from '@/shared/model/command'
import type { NoteLookup, PaletteLists } from '../../types'
import type { Command } from '@/entities/command'
import { findIcon, type CommandTarget, type RunSupport } from '@/shared/model/command'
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

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

const getItemIds = (groups: ReturnType<typeof createPalette>['commands']['view']['groups']) =>
  Object.fromEntries(groups.value.map((group) => [group.id, group.items.map((item) => item.id)]))

const getEmptyMessage = (
  groups: ReturnType<typeof createPalette>['commands']['view']['groups'],
  id: string,
) => groups.value.find((group) => group.id === id)?.silence

describe('a command that offers a list the window holds', () => {
  /** The themes, in the two groups they come off, and one group holding none. */
  const THEMES: readonly StepGroup[] = [
    {
      id: 'shipping',
      title: 'Built-in',
      items: [
        { id: 'preset:numen', title: 'numen', detail: 'Current' },
        { id: 'preset:dracula', title: 'dracula' },
      ],
    },
    { id: 'owned', title: 'Custom themes', items: [], silence: 'A .css file there is one' },
  ]

  /** The three halves, drawn and not to be chosen, as a pinned theme leaves them. */
  const HALVES: readonly StepGroup[] = [
    {
      id: 'half',
      title: 'Light and dark',
      items: [
        { id: 'mode:system', title: 'System', isDisabled: true },
        { id: 'mode:light', title: 'Light', detail: 'The applied theme sets this itself' },
      ],
    },
  ]

  const target = {
    [THEME_ID]: THEMES,
    [MODE_ID]: HALVES,
  }

  it('offers the groups the window holds, each under its own name', () => {
    const { commands } = createPalette({}, [], target)
    commands.palette.startCommand(THEME_ID, front())

    expect(commands.navigation.crumb.value).toBe(THEME_TEXT)
    expect(commands.navigation.placeholder.value).toBe(t('palette.searchItems'))
    expect(commands.view.groups.value.map((group) => group.title)).toStrictEqual([
      'Built-in',
      'Custom themes',
    ])
    expect(getItemIds(commands.view.groups)).toStrictEqual({
      shipping: ['preset:numen', 'preset:dracula'],
      owned: [],
    })
    expect(getEmptyMessage(commands.view.groups, 'owned')).toBe('A .css file there is one')
  })

  it('draws its items with the icon of the command, and no icon outside the step', () => {
    const { commands } = createPalette({}, [], target)
    expect(commands.view.findItemIcon()).toBeNull()

    commands.palette.startCommand(THEME_ID, front())

    expect(commands.view.findItemIcon()).toBe(findIcon(THEME_ID))
  })

  it('draws a vault of this device with the folder icon in the vault step', () => {
    const { commands } = createPalette({}, [], target)

    commands.palette.startCommand('app:vault.open', front())

    expect(commands.view.findItemIcon()).toBe(Folder)
  })

  it('offers each command the list it holds for that command', () => {
    const { commands } = createPalette({}, [], target)
    commands.palette.startCommand(MODE_ID, front())

    expect(commands.navigation.crumb.value).toBe(MODE_TEXT)
    expect(getItemIds(commands.view.groups)).toStrictEqual({
      half: ['mode:system', 'mode:light'],
    })
  })

  it('keeps to the rows the words typed name, and marks where they match', async () => {
    const { commands } = createPalette({}, [], target)
    commands.palette.startCommand(THEME_ID, front())

    await commands.palette.setTyped('rac')

    expect(getItemIds(commands.view.groups)).toStrictEqual({
      shipping: ['preset:dracula'],
      owned: [],
    })
    expect(commands.view.groups.value[0]?.items[0]?.at).toStrictEqual([{ start: 1, end: 4 }])
  })

  it('draws a row the window says cannot be chosen, and chooses nothing by it', () => {
    const { commands } = createPalette({}, [], target)
    commands.palette.startCommand(MODE_ID, front())

    expect(commands.view.groups.value[0]?.items[0]?.isDisabled).toBe(true)
    expect(chooseRow(commands, 'mode:system')).toBeNull()
    expect(chooseRow(commands, 'mode:none')).toBeNull()
  })

  it('returns the row that was chosen, from whichever group it stood in', () => {
    const { commands } = createPalette({}, [], target)
    commands.palette.startCommand(THEME_ID, front())

    expect(chooseRow(commands, 'preset:dracula')).toStrictEqual({
      id: THEME_ID,
      target: {
        path: 'physics/Ontology.md',
        title: 'Ontology',
        file: '',
        others: [],
        kind: 'note',
        tab: 'tab',
        vault: { id: 'physics', name: 'Physics' },
      },
      note: null,
      name: 'preset:dracula',
    })
  })

  it('says which command the keyboard is standing in, and that it remains nowhere after', () => {
    const { commands, displayedLists } = createPalette({}, [], target)
    commands.palette.startCommand(MODE_ID, front())

    commands.palette.previewItem('mode:light')
    commands.navigation.leaveStep()
    commands.palette.startCommand(THEME_ID, front())
    commands.palette.previewItem('preset:dracula')
    commands.palette.setOpen(false)

    expect(displayedLists).toStrictEqual([
      `${MODE_ID} mode:light`,
      `${MODE_ID} `,
      `${THEME_ID} preset:dracula`,
      `${THEME_ID} `,
    ])
  })

  it('says nothing about where the keyboard is at a step that shows nothing', () => {
    const { commands, displayedLists } = createPalette({}, [], target)
    commands.palette.startCommand('app:note.createChild', front())

    commands.palette.previewItem('anything')
    commands.navigation.leaveStep()

    expect(displayedLists).toStrictEqual([])
  })
})

describe('leaving a step', () => {
  it('returns to the commands, and the palette stays open', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())

    commands.navigation.leaveStep()

    expect(commands.palette.open.value).toBe(true)
    expect(commands.view.groups.value.map((group) => group.id)).toStrictEqual([
      'note',
      'file',
      'window',
      'settings',
      'vault',
    ])
  })

  it('puts the commands away from the commands themselves', () => {
    const { commands } = createPalette()

    commands.navigation.leaveStep()

    expect(commands.palette.open.value).toBe(false)
  })

  it('passes the field back to the search from the commands themselves', () => {
    const { commands } = createPalette()

    expect(commands.navigation.goBack()).toBe(true)
    expect(commands.palette.open.value).toBe(false)
  })

  it('keeps the field on a step, and drops the step', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())

    expect(commands.navigation.goBack()).toBe(false)
    expect(commands.navigation.crumb.value).toBe(t('palette.command'))
  })

  it('is a step of its own to the palette, every time', () => {
    const { commands } = createPalette()
    const steps = [commands.navigation.step.value]
    commands.palette.startCommand('app:note.createChild', front())
    steps.push(commands.navigation.step.value)
    commands.navigation.leaveStep()
    steps.push(commands.navigation.step.value)
    commands.palette.startCommand('app:note.rename', front())
    steps.push(commands.navigation.step.value)

    expect(new Set(steps).size).toBe(3)
    expect(steps[1]).not.toBe(steps[3])
  })
})

describe('a command requested for from outside the palette', () => {
  it('carries out a command that needs nothing with no name', () => {
    const { commands } = createPalette()

    expect(commands.palette.startCommand('app:file.copyPath', front())?.name).toBe('')
  })

  it('starts from no step where the palette was shut with a step standing', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.rename', front())
    commands.palette.open.value = false

    commands.palette.startCommand('app:note.rename', front())
    commands.navigation.leaveStep()

    expect(commands.navigation.crumb.value).toBe(t('palette.command'))
  })

  it('opens the palette where it asks for what it needs', () => {
    const { commands } = createPalette()
    commands.palette.setOpen(false)

    expect(commands.palette.startCommand('app:note.rename', front())).toBeNull()
    expect(commands.palette.open.value).toBe(true)
    expect(commands.navigation.crumb.value).toBe(t('commands.renameNote'))
  })

  it('leaves the palette shut where it needs nothing', () => {
    const { commands } = createPalette()
    commands.palette.setOpen(false)

    expect(commands.palette.startCommand('app:file.copyPath', front())?.id).toBe(
      'app:file.copyPath',
    )
    expect(commands.palette.open.value).toBe(false)
  })
})

describe('the commands over the vaults an installation holds', () => {
  /** Only renaming is over the vault in front. The rest ask for one first. */
  it('omits rename command when no vault is active', () => {
    const { commands } = createPalette({ vault: { id: '', name: '' } })

    expect(getItemIds(commands.view.groups).vault).toStrictEqual([
      'app:file.open#note',
      'app:vault.open',
      'app:vault.create',
      'app:vault.remove',
      'app:vault.erase',
      'app:trash.empty',
    ])
  })
})

describe('the trash emptied', () => {
  it('is confirmed over the vault in front, saying it cannot be undone', () => {
    const { commands } = createPalette()

    commands.palette.startCommand('app:trash.empty', front())

    expect(commands.view.groups.value[0]?.items.map((item) => item.title)).toStrictEqual([
      t('vault.keepTrash'),
      'Empty the trash of “Physics”',
    ])
    expect(commands.view.groups.value[0]?.items[1]?.detail).toBe(t('vault.cannotUndo'))
  })

  it('is carried out once the question is answered with yes', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:trash.empty', front())

    expect(chooseRow(commands, 1)).toMatchObject({ id: 'app:trash.empty' })
  })

  it('is left alone when answered with no', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:trash.empty', front())

    expect(chooseRow(commands, 0)).toBeNull()
  })
})

describe('a command that asks for a vault', () => {
  const two = () => installation(vault('physics', 'Physics'), vault('heat', 'Heat'))

  it('lists the vaults the installation holds, each at the folder it remains in', async () => {
    const { commands } = createPalette({}, [], {}, two())
    commands.palette.startCommand('app:vault.open', front())

    await settle()

    expect(commands.view.groups.value[0]?.items.map((item) => item.id)).toStrictEqual([
      'physics',
      'heat',
    ])
    expect(commands.view.groups.value[0]?.items[1]?.detail).toBe('/vaults/Heat')
  })

  it('draws the emoji a vault name starts with as its icon, and lists the rest of the name', async () => {
    const boxes = vault('boxes', '📦 Hare Krishna 2')
    const { commands } = createPalette({}, [], {}, installation(boxes, vault('heat', 'Heat')))
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(commands.view.groups.value[0]?.items.map((item) => item.title)).toStrictEqual([
      'Hare Krishna 2',
      'Heat',
    ])
    expect(commands.view.findItemEmoji('boxes')).toBe('📦')
    expect(commands.view.findItemEmoji('heat')).toBe('')
  })

  it('finds a vault by its whole name, the emoji included', async () => {
    const { commands } = createPalette(
      {},
      [],
      {},
      installation(vault('boxes', '📦 Hare Krishna 2')),
    )
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    await commands.palette.setTyped('📦')

    expect(commands.view.groups.value[0]?.items.map((item) => item.id)).toStrictEqual(['boxes'])
  })

  it('draws no emoji outside the step that asks for a vault', async () => {
    const { commands } = createPalette({}, [], {}, installation(vault('boxes', '📦 Boxes')))
    commands.palette.startCommand('app:trash.empty', front())
    await settle()

    expect(commands.view.findItemEmoji('boxes')).toBe('')
  })

  it('marks the vault another plugin manages as read only', async () => {
    const shared = { ...vault('food', 'Food'), isReadOnly: true }
    const { commands } = createPalette({}, [], {}, installation(shared))
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(commands.view.groups.value[0]?.items[0]?.detail).toBe(
      `${t('palette.readOnly')} · /vaults/Food`,
    )
  })

  /** The folder may be on an unmounted volume, and the vault stays listed. */
  it('marks the vault whose folder is not there, and names where it looked', async () => {
    const { commands } = createPalette({}, [], {}, installation(vault('gone', 'Gone', true)))
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(commands.view.groups.value[0]?.items[0]?.isDisabled).toBe(true)
    expect(commands.view.groups.value[0]?.items[0]?.detail).toBe(
      `${t('palette.missing')} · /vaults/Gone`,
    )
    expect(chooseRow(commands, 'gone')).toBeNull()
  })

  /**
   * The window always relies on something, so the vault in front is not one
   * the list takes. It is drawn with the reason beside it, and choosing it
   * does nothing.
   */
  it('marks active vault and ignores duplicate selection', async () => {
    const { commands } = createPalette({}, [], {}, two())
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(commands.view.groups.value[0]?.items[0]?.isDisabled).toBe(true)
    expect(commands.view.groups.value[0]?.items[0]?.detail).toBe(
      `${t('palette.current')} · /vaults/Physics`,
    )
    expect(chooseRow(commands, 'physics')).toBeNull()
  })

  it('says on every row what choosing it asks for', async () => {
    const { commands } = createPalette({}, [], {}, two())
    commands.palette.startCommand('app:vault.remove', front())
    await settle()

    expect(commands.view.groups.value[0]?.items[1]?.actions?.[0]?.text).toBe(
      t('commands.removeVault'),
    )
  })

  it('uses selected vault over active vault', async () => {
    const { commands } = createPalette({}, [], {}, two())
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(chooseRow(commands, 'heat')).toMatchObject({
      id: 'app:vault.open',
      target: { vault: { id: 'heat', name: 'Heat' } },
    })
  })

  it('keeps the vaults the words typed name, so the field means something', async () => {
    const { commands } = createPalette({}, [], {}, two())
    commands.palette.startCommand('app:vault.open', front())
    await settle()

    await commands.palette.setTyped('hea')

    expect(commands.view.groups.value[0]?.items.map((item) => item.id)).toStrictEqual(['heat'])
  })

  it('says the list could not be requested, in the window’s own words', async () => {
    vi.spyOn(console, 'error').mockImplementation(vi.fn())
    const activeTarget = ref(front())
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => Promise.reject(new Error('the list is not there')),
      },
      getTarget: () => activeTarget.value,
      knows: { getTitle: () => '', getTabAt: () => null },
      lists: { getStepGroups: () => [], applyItemPreview: vi.fn() },
      runs: runSupport(),
      wait: vi.fn(() => Promise.resolve()),
      getCommands: createAppCommands,
    })
    commands.palette.setOpen(true)

    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(commands.view.groups.value[0]?.silence).toBe(t('palette.searchFailed'))
  })
})

describe('renaming the vault in front', () => {
  it('remains filled with the name the vault has now', () => {
    const { commands } = createPalette()

    commands.palette.startCommand('app:vault.rename', front())

    expect(commands.navigation.crumb.value).toBe(t('commands.renameVault'))
    expect(commands.palette.typed.value).toBe('Physics')
  })

  it('passes name to active vault', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:vault.rename', front())
    commands.palette.setTyped('Heat').catch(rethrow)

    expect(chooseRow(commands)).toMatchObject({
      id: 'app:vault.rename',
      name: 'Heat',
      target: { vault: { id: 'physics', name: 'Physics' } },
    })
  })
})

/**
 * The window always relies on a vault, so neither of these is over the one in
 * front. Both ask for a vault first, and everything they say after is about
 * the vault that was chosen.
 */
describe('a vault taken off the list', () => {
  /** The list opened, and the vault the window is not showing chosen off it. */
  const chooseVault = async (id: string) => {
    const { commands } = createPalette(
      {},
      [],
      {},
      installation(vault('physics', 'Physics'), vault('heat', 'Heat')),
    )
    commands.palette.startCommand(id, front())
    await settle()
    chooseRow(commands, 'heat')
    return commands
  }

  it('is confirmed over the vault that was chosen, saying the folder stays', async () => {
    const commands = await chooseVault('app:vault.remove')

    expect(commands.view.groups.value[0]?.items.map((item) => item.title)).toStrictEqual([
      t('vault.keepVault'),
      'Remove “Heat”',
    ])
    expect(commands.view.groups.value[0]?.items[0]?.title).toBe(t('vault.keepVault'))
    expect(commands.view.groups.value[0]?.items[1]?.title).toBe('Remove “Heat”')
    expect(commands.view.groups.value[0]?.items[1]?.detail).toBe(t('vault.folderStays'))
  })

  it('is carried out over that vault once the question is answered', async () => {
    const commands = await chooseVault('app:vault.remove')

    expect(chooseRow(commands, 1)).toMatchObject({
      id: 'app:vault.remove',
      target: { vault: { id: 'heat', name: 'Heat' } },
    })
  })

  it('pops the confirmation step and returns null when answered with no', async () => {
    const commands = await chooseVault('app:vault.remove')

    expect(chooseRow(commands, 0)).toBeNull()
    expect(commands.view.groups.value[0]?.id).toBe('vaults')
  })

  it('returns the list, with the vaults on it, where the step is left', async () => {
    const commands = await chooseVault('app:vault.remove')

    commands.navigation.leaveStep()
    await settle()

    expect(commands.view.groups.value[0]?.id).toBe('vaults')
    expect(commands.view.groups.value[0]?.items.map((item) => item.id)).toStrictEqual([
      'physics',
      'heat',
    ])
  })

  it('waits for the name of the vault chosen, and says where its folder is located', async () => {
    const commands = await chooseVault('app:vault.erase')

    expect(commands.view.groups.value[0]?.items[0]?.title).toBe('Erase “Heat”')
    expect(commands.view.groups.value[0]?.items[0]?.detail).toBe(t('vault.folderToTrash'))
    expect(commands.view.groups.value[0]?.items[0]?.isDisabled).toBe(true)
    expect(commands.navigation.placeholder.value).toBe(t('vault.typeName'))
    expect(chooseRow(commands)).toBeNull()
  })

  it('submits once the name of that vault is what was typed', async () => {
    const commands = await chooseVault('app:vault.erase')

    commands.palette.setTyped('Heat').catch(rethrow)

    expect(commands.view.groups.value[0]?.items[0]?.isDisabled).toBe(false)
    expect(chooseRow(commands)).toMatchObject({
      id: 'app:vault.erase',
      target: { vault: { id: 'heat', name: 'Heat' } },
    })
  })

  it('ignores active vault name', async () => {
    const commands = await chooseVault('app:vault.erase')

    commands.palette.setTyped('Physics').catch(rethrow)

    expect(chooseRow(commands)).toBeNull()
  })
})
