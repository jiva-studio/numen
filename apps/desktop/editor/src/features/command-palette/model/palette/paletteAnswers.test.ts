import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { runSupport } from './runSupport'
import type { StepGroup } from '@/shared/model/command'
import type { NoteLookup, PaletteLists } from '../../types'
import type { Command } from '@/entities/command'
import { type CommandTarget, type RunSupport } from '@/shared/model/command'
import { createCommandPalette } from './palette'
import type { VaultList, Vault } from '@/entities/vault'
import type { NameMatch } from '../search/search'
import { WORDS as windowWords } from '@/shared/ui/words'
import { PALETTE_WORDS } from '../../words'
import { createAppCommands } from '@/testing/appCommands'
import { createDeferred, type Deferred } from '@/testing/deferred'

const words = { ...windowWords, ...PALETTE_WORDS }

function rethrow(error: unknown): never {
  throw error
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

const getEmptyMessage = (
  groups: ReturnType<typeof createPalette>['commands']['view']['groups'],
  id: string,
) => groups.value.find((group) => group.id === id)?.silence

const createSlowPalette = (commandLists: Record<string, readonly StepGroup[]> = {}) => {
  const names: Deferred<readonly NameMatch[]>[] = []
  const lists: Deferred<VaultList>[] = []
  const holds: Deferred<void>[] = []
  const request: string[] = []
  const signals: (AbortSignal | undefined)[] = []
  const core = {
    searchNames: (query: string, _limit: number, signal?: AbortSignal) => {
      request.push(query)
      signals.push(signal)
      const one = createDeferred<readonly NameMatch[]>()
      names.push(one)
      return one.promise
    },
    listVaults: () => {
      const one = createDeferred<VaultList>()
      lists.push(one)
      return one.promise
    },
  }
  const hold = { isOn: false }
  const wait = () => {
    if (!hold.isOn) return Promise.resolve()
    const one = createDeferred<void>()
    holds.push(one)
    return one.promise
  }
  const commands = createCommandPalette({
    core,
    words,
    getTarget: () => front(),
    knows: createLookup().knows,
    lists: createLists(commandLists).paletteLists,
    runs: runSupport(),
    wait,
    getCommands: createAppCommands,
  })
  return { commands, names, lists, holds, hold, requests: request, signals }
}

const describeGroup = (groups: ReturnType<typeof createPalette>['commands']['view']['groups']) => {
  const group = groups.value[0]
  return {
    items: group?.items.map((item) => item.id),
    isWorking: group?.isWorking,
    silence: group?.silence,
  }
}

describe('the palette before it is first opened', () => {
  it('holds nothing typed', () => {
    const { commands } = createSlowPalette()

    expect(commands.palette.typed.value).toBe('')
  })
})

describe('a step that asks for a note, as the vault answers', () => {
  it('opens working at nothing and asking for a note', () => {
    const { commands } = createSlowPalette()

    commands.palette.startCommand('app:file.open#note', front())

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: false,
      silence: words.typeNote,
    })
  })

  it('opens saying nothing of a list a step before it could not ask', async () => {
    const { commands, lists } = createSlowPalette()
    commands.palette.startCommand('app:vault.open', front())
    lists[0]?.fail('the list is not there')
    await settle()
    commands.navigation.leaveStep()

    commands.palette.startCommand('app:file.open#note', front())

    expect(getEmptyMessage(commands.view.groups, 'picking')).toBe(words.typeNote)
  })

  it('is working while the vault has not answered', async () => {
    const { commands } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())

    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: true,
      silence: words.noneFound,
    })
  })

  it('stops working once the vault answers', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    names[0]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: ['physics/Entropy.md'],
      isWorking: false,
      silence: words.noneFound,
    })
  })

  it('asks about the words and not the spaces around them', async () => {
    const { commands, requests } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())

    commands.palette.setTyped('  en  ').catch(rethrow)
    await settle()

    expect(requests).toStrictEqual(['en'])
  })

  it('asks nothing once what was typed is taken back, and draws nothing found', async () => {
    const { commands, names, requests, signals } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()
    expect(signals[0]?.aborted).toBe(false)

    commands.palette.setTyped('').catch(rethrow)
    await settle()
    expect(signals[0]?.aborted).toBe(true)

    names[0]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()

    expect(requests).toStrictEqual(['en'])
    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: false,
      silence: words.typeNote,
    })
  })

  it('asks nothing about a keystroke another one overtook while it waited', async () => {
    const { commands, holds, hold, requests } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    hold.isOn = true

    commands.palette.setTyped('e').catch(rethrow)
    commands.palette.setTyped('en').catch(rethrow)
    holds[0]?.answer()
    await settle()

    expect(requests).toStrictEqual([])

    holds[1]?.answer()
    await settle()

    expect(requests).toStrictEqual(['en'])
  })

  it('stops the name question a newer query overtakes', async () => {
    const { commands, signals } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('e').catch(rethrow)
    await settle()

    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    expect(signals.map((one) => one?.aborted)).toStrictEqual([true, false])
  })

  it('stops the name question when the palette closes', async () => {
    const { commands, signals } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    commands.palette.setOpen(false)

    expect(signals.map((one) => one?.aborted)).toStrictEqual([true])
  })

  it('draws the answer to the question requested last, whatever lands after it', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('e').catch(rethrow)
    await settle()
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    names[1]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()
    names[0]?.answer([name('Ether.md', 'Ether')])
    await settle()

    expect(describeGroup(commands.view.groups).items).toStrictEqual(['physics/Entropy.md'])
  })

  it('draws no failure of a superseded query', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('e').catch(rethrow)
    await settle()
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    names[1]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()
    names[0]?.fail('the vault went away')
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: ['physics/Entropy.md'],
      isWorking: false,
      silence: words.noneFound,
    })
  })

  it('keeps working where only a superseded query has a result', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('e').catch(rethrow)
    await settle()
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    names[0]?.answer([name('Ether.md', 'Ether')])
    await settle()

    expect(describeGroup(commands.view.groups).isWorking).toBe(true)
  })

  it('holds nothing where the vault could not answer', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    names[0]?.fail('no model is set')
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: false,
      silence: words.noQuery,
    })
  })

  it('says nothing of a failure while the next question is out', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('e').catch(rethrow)
    await settle()
    names[0]?.fail('no model is set')
    await settle()

    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    expect(getEmptyMessage(commands.view.groups, 'picking')).toBe(words.noneFound)
  })

  it('draws no answer to a question requested at a step that was left', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()
    commands.navigation.leaveStep()
    commands.palette.startCommand('app:file.open#note', front())

    names[0]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()

    expect(describeGroup(commands.view.groups).items).toStrictEqual([])
  })

  it('knows no note of an answer that lands after the palette is put away', async () => {
    const { commands, names } = createSlowPalette()
    commands.palette.setOpen(true)
    commands.palette.startCommand('app:file.open#note', front())
    commands.palette.setTyped('en').catch(rethrow)
    await settle()

    commands.palette.setOpen(false)
    names[0]?.answer([name('physics/Entropy.md', 'Entropy')])
    await settle()

    expect(commands.view.findTabKind('physics/Entropy.md')).toBeNull()
  })

  it('asks the vault nothing at a step that does not pick a note', async () => {
    const { commands, requests } = createSlowPalette()
    commands.palette.startCommand('app:note.createChild', front())

    commands.palette.setTyped('Entropy').catch(rethrow)
    await settle()

    expect(requests).toStrictEqual([])
  })
})

describe('a step that asks for a vault, as the list answers', () => {
  const two = () => installation(vault('physics', 'Physics'), vault('heat', 'Heat'))

  it('holds nothing and is working while the list has not returned', async () => {
    const { commands } = createSlowPalette()

    commands.palette.startCommand('app:vault.open', front())
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: true,
      silence: words.noneFound,
    })
  })

  it('draws the list requested for last, and is working until that one is back', async () => {
    const { commands, lists } = createSlowPalette()
    commands.palette.startCommand('app:vault.open', front())
    commands.navigation.leaveStep()
    commands.palette.startCommand('app:vault.open', front())

    lists[0]?.answer(two())
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: true,
      silence: words.noneFound,
    })

    lists[1]?.answer(installation(vault('heat', 'Heat')))
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: ['heat'],
      isWorking: false,
      silence: words.noneFound,
    })
  })

  it('draws no failure of a superseded list request', async () => {
    const { commands, lists } = createSlowPalette()
    commands.palette.startCommand('app:vault.open', front())
    commands.navigation.leaveStep()
    commands.palette.startCommand('app:vault.open', front())

    lists[1]?.answer(two())
    await settle()
    lists[0]?.fail('the list is not there')
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: ['physics', 'heat'],
      isWorking: false,
      silence: words.noneFound,
    })
  })

  it('holds nothing where the list could not be requested', async () => {
    const { commands, lists } = createSlowPalette()
    commands.palette.startCommand('app:vault.open', front())

    lists[0]?.fail('the list is not there')
    await settle()

    expect(describeGroup(commands.view.groups)).toStrictEqual({
      items: [],
      isWorking: false,
      silence: words.noQuery,
    })
  })

  it('keeps the vaults the words typed name, around the spaces typed', async () => {
    const { commands, lists } = createSlowPalette()
    commands.palette.startCommand('app:vault.open', front())
    lists[0]?.answer(two())
    await settle()

    await commands.palette.setTyped('  hea  ')

    expect(describeGroup(commands.view.groups).items).toStrictEqual(['heat'])
  })
})

describe('a command requested for while a step remains open', () => {
  it('remains over that step, and leaving it returns to it', () => {
    const { commands } = createPalette()
    commands.palette.startCommand('app:note.createChild', front())

    commands.palette.startCommand('app:note.rename', front())
    commands.navigation.leaveStep()

    expect(commands.navigation.crumb.value).toBe(words.child)
  })
})
