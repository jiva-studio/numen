import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { Palette } from '@numen/workbench'
import type { SlotCommand } from '@numen/plugin-loader'
import { WORDS as windowWords } from '@/shared/ui/words'
import { PALETTE_WORDS } from '../words'
import { createAppCommands } from '@/testing/appCommands'
import { createPickerSession } from '../model/picker/createPickerSession'
import { runSupport } from '../model/palette/runSupport'
import { createCommandPalette } from '../model/palette/palette'
import { useSearch, type NameMatch, type SearchDeps } from '../model/search/search'
import type { SearchResult } from '../model/search/lookup'
import type { CommandDeps } from '@/shared/model/command'
import { createCommandRegistry } from '@/shared/model/command'
import type { CommandTarget } from '@/shared/model/command'
import CommandPalette from './CommandPalette.vue'
import { createDeferred } from '@/testing/deferred'

const words = { ...windowWords, ...PALETTE_WORDS }

const COPY_PATH = 'app:file.copyPath'
const copyPath = vi.fn()

let registry = createCommandRegistry()

beforeEach(() => {
  copyPath.mockClear()
  registry = createCommandRegistry()
  registry.register(COPY_PATH, copyPath)
})

const ATLAS = 'org.example.atlas'
const SHOW: SlotCommand = {
  kind: 'command',
  key: `${ATLAS}/command/graph.showNote`,
  pluginId: ATLAS,
  command: `${ATLAS}:graph.showNote`,
  title: 'Show note in plex',
  shortcut: '',
  hasItems: false,
}

const inFront: CommandTarget = {
  tab: 'tab',
  kind: 'note',
  path: 'physics/Being.md',
  title: 'Being',
  file: 'physics/Being.md',
  vault: { id: 'physics', name: 'Physics' },
  isReady: true,
}

const heading: NameMatch = {
  path: 'reef/Coral.md',
  title: 'Coral',
  heading: 'Polyps',
  line: 7,
  at: [],
  type: 'note',
}

const byName: NameMatch = { ...heading, heading: '', line: -1 }

const noteResult: SearchResult = {
  path: 'reef/Coral.md',
  title: 'Coral',
  isNote: true,
  type: 'note',
  selector: null,
  text: 'polyps build the reef',
  start: 12,
  length: 4,
  matchLine: 3,
  matchRanges: [],
}

const bookResult: SearchResult = {
  ...noteResult,
  path: 'books/Atlas.pdf',
  title: '',
  isNote: false,
  selector: { page: 3 },
}

const now = () => Promise.resolve()
const flushPromises = async () => {
  for (let turn = 0; turn < 8; turn += 1) await Promise.resolve()
}

async function mountField(
  found: { names?: NameMatch[]; searchResults?: SearchResult[] },
  text: string,
  showSilence = false,
) {
  const core: SearchDeps = {
    searchNames: async () => found.names ?? [],
    search: async (_query, mode) => (mode === 'words' ? (found.searchResults ?? []) : []),
  }
  const search = useSearch(core, words, {
    wait: now,
    getTarget: () => inFront,
    menu: { getEntries: () => [SHOW] },
  })
  const commands = createCommandPalette({
    core: { searchNames: async () => [], listVaults: async () => ({ vaults: [], showing: '' }) },
    words,
    getTarget: () => inFront,
    knows: { getTitle: () => '', getTabAt: () => null },
    lists: { getStepGroups: () => [], applyItemPreview: () => undefined },
    runs: runSupport(),
    getCommands: createAppCommands,
  })
  search.setOpen(true)
  await search.setTyped(text)
  await flushPromises()
  const runChoice = vi.fn()
  const picker = createPickerSession()
  const field = mount(CommandPalette, {
    props: {
      commands,
      search,
      doing: { writeMessage: vi.fn(), registry } as unknown as CommandDeps,
      getTarget: () => inFront,
      places: {},
      runChoice,
      picker,
    },
    global: {
      stubs: { Palette: showSilence ? { template: '<div><slot name="silence" /></div>' } : true },
    },
  })
  const choose = async (item: string, action: string) => {
    field.findComponent(Palette).vm.$emit('choose', item, action)
    await flushPromises()
  }
  const rows = search.groups.value.flatMap((group) =>
    group.items.map((one) => ({ item: one.id, actions: one.actions?.map((a) => a.id) ?? [] })),
  )
  return { search, commands, runChoice, choose, rows, field, picker }
}

describe('choosing an action of a row of the search', () => {
  it('runs the choice the search answers for every action of every row, and nothing else', async () => {
    const found = { names: [byName, heading], searchResults: [noteResult, bookResult] }
    const choices = (await mountField(found, 'coral')).rows.flatMap((row) =>
      row.actions.map((action) => [row.item, action] as const),
    )
    expect(choices.length).toBeGreaterThanOrEqual(6)

    for (const [item, action] of choices) {
      const one = await mountField(found, 'coral')
      const expected = one.search.chooseResult(item, action)
      expect(expected, `${item} ${action}`).not.toBeNull()

      await one.choose(item, action)

      expect(one.runChoice, `${item} ${action}`).toHaveBeenCalledExactlyOnceWith(expected)
    }
    expect(copyPath).not.toHaveBeenCalled()
  })

  it('runs the command that opens a document over its file for the action of a document', async () => {
    const one = await mountField({ searchResults: [bookResult] }, 'reef')
    const row = one.rows.find((each) => each.item.includes('books/Atlas.pdf'))
    expect(row).toBeDefined()

    await one.choose(row!.item, 'app:file.open#document')

    expect(one.runChoice).toHaveBeenCalledExactlyOnceWith({
      command: 'app:file.open#document',
      over: { path: '', file: 'books/Atlas.pdf', title: '', selector: { page: 3 } },
      input: '',
    })
  })

  it('closes the search once and runs the choice once', async () => {
    const one = await mountField({ searchResults: [bookResult] }, 'reef')
    const row = one.rows.find((each) => each.item.includes('books/Atlas.pdf'))
    expect(row).toBeDefined()
    expect(one.search.open.value).toBe(true)

    await one.choose(row!.item, 'app:file.open#document')

    expect(one.search.open.value).toBe(false)
    expect(one.runChoice).toHaveBeenCalledTimes(1)
  })

  it('runs nothing for an action the row does not carry', async () => {
    const one = await mountField({ searchResults: [bookResult] }, 'reef')
    const row = one.rows.find((each) => each.item.includes('books/Atlas.pdf'))
    expect(row).toBeDefined()

    await one.choose(row!.item, 'note')

    expect(one.runChoice).not.toHaveBeenCalled()
    expect(copyPath).not.toHaveBeenCalled()
  })
})

describe('choosing an action that creates a note on a row of the search', () => {
  it.each([
    'app:note.create',
    'app:note.createChild',
    'app:note.createParent',
    'app:note.createJump',
  ])(
    'runs %s with the words typed as its input, as a command and not as a branch',
    async (action) => {
      const one = await mountField({ names: [byName] }, '  Entropy  ')

      await one.choose(byName.path, action)

      expect(one.runChoice).toHaveBeenCalledExactlyOnceWith({
        command: action,
        over: null,
        input: 'Entropy',
      })
      expect(copyPath).not.toHaveBeenCalled()
      expect(one.search.open.value).toBe(false)
    },
  )
})

describe('choosing a row of the commands', () => {
  it('runs the invocation of the command with the deps of the window and no choice of a result', async () => {
    const one = await mountField({}, 'x')
    expect(one.field.findComponent(Palette).props('step')).toBe('')
    expect(one.field.findComponent(Palette).props('opensOn')).toBe('')
    one.search.setOpen(false)
    one.commands.palette.setOpen(true)
    await flushPromises()
    expect(one.field.findComponent(Palette).props('isBusy')).toBe(false)

    await one.choose(COPY_PATH, COPY_PATH)

    expect(one.commands.palette.open.value).toBe(false)
    expect(copyPath).toHaveBeenCalledTimes(1)
    expect(one.runChoice).not.toHaveBeenCalled()
  })

  it('switches to commands when > is typed into an empty search and closes search on dismiss', async () => {
    const one = await mountField({}, '')
    expect(one.search.open.value).toBe(true)
    expect(one.commands.palette.open.value).toBe(false)

    one.field.findComponent(Palette).vm.$emit('dismiss')
    expect(one.search.open.value).toBe(false)
    expect(one.commands.palette.open.value).toBe(false)

    one.search.setOpen(true)
    one.field.findComponent(Palette).vm.$emit('update:modelValue', '>')
    expect(one.search.open.value).toBe(false)
    expect(one.commands.palette.open.value).toBe(true)

    one.field.findComponent(Palette).vm.$emit('back')
    expect(one.commands.palette.open.value).toBe(false)
    expect(one.search.open.value).toBe(true)
  })
})

describe('the highlight of the search menu as groups answer', () => {
  it('keeps the highlight on the selected row when another search group answers', async () => {
    const names = [createDeferred<NameMatch[]>(), createDeferred<NameMatch[]>()]
    const wordsGroup = [createDeferred<SearchResult[]>(), createDeferred<SearchResult[]>()]
    const meaningGroup = [createDeferred<SearchResult[]>(), createDeferred<SearchResult[]>()]
    const holds = [createDeferred<void>(), createDeferred<void>()]
    let namesTurn = 0
    let wordsTurn = 0
    let meaningTurn = 0
    let holdTurn = 0
    const core: SearchDeps = {
      searchNames: () => names[namesTurn++]!.promise,
      search: (_query, mode) =>
        mode === 'words' ? wordsGroup[wordsTurn++]!.promise : meaningGroup[meaningTurn++]!.promise,
    }
    const search = useSearch(core, words, {
      wait: () => holds[holdTurn++]!.promise,
      getTarget: () => inFront,
      menu: { getEntries: () => [SHOW] },
    })
    const commands = createCommandPalette({
      core: { searchNames: async () => [], listVaults: async () => ({ vaults: [], showing: '' }) },
      words,
      getTarget: () => inFront,
      knows: { getTitle: () => '', getTabAt: () => null },
      lists: { getStepGroups: () => [], applyItemPreview: () => undefined },
      runs: runSupport(),
    })
    const field = mount(CommandPalette, {
      props: {
        commands,
        search,
        doing: { registry } as unknown as CommandDeps,
        getTarget: () => inFront,
        places: {},
        runChoice: vi.fn(),
        picker: createPickerSession(),
      },
      global: { stubs: { teleport: true } },
    })

    try {
      search.setOpen(true)
      await flushPromises()

      await field.get('input[type="text"]').setValue('coral')
      await flushPromises()
      expect(field.findAll('[role="option"]')).toHaveLength(0)

      holds[0]!.answer()
      await flushPromises()
      names[0]!.answer([byName, heading])
      wordsGroup[0]!.answer([noteResult])
      meaningGroup[0]!.answer([bookResult])
      await flushPromises()

      await field.get('input[type="text"]').setValue('entropy')
      await flushPromises()
      expect(field.findAll('[role="option"]')).toHaveLength(0)

      holds[1]!.answer()
      await flushPromises()

      names[1]!.answer([
        { ...byName, path: 'notes/Entropy.md', title: 'Entropy' },
        { ...byName, path: 'notes/Thermodynamics.md', title: 'Thermodynamics' },
      ])
      await flushPromises()

      const input = field.get('input[type="text"]')
      const selectedTitle = () =>
        field.get('[role="option"][aria-selected="true"] [data-palette="name"]').text()

      expect(selectedTitle()).toBe('Entropy')

      await input.trigger('keydown', { key: 'ArrowDown' })
      await flushPromises()

      expect(selectedTitle()).toBe('Thermodynamics')

      wordsGroup[1]!.answer([noteResult])
      await flushPromises()

      expect(selectedTitle()).toBe('Thermodynamics')

      meaningGroup[1]!.answer([bookResult])
      await flushPromises()

      expect(selectedTitle()).toBe('Thermodynamics')
    } finally {
      field.unmount()
    }
  })
})

describe('the empty state of the search', () => {
  it('shows the typed words and the icon when nothing is found', async () => {
    const one = await mountField({}, '  oo  ', true)

    expect(one.field.get('[data-palette="nothing-text"]').text()).toBe('No results for “oo”')
    expect(one.field.find('[data-palette="nothing-icon"]').exists()).toBe(true)
  })

  it('is absent while results exist', async () => {
    const one = await mountField({ searchResults: [bookResult] }, 'reef', true)

    expect(one.field.find('[data-palette="nothing-text"]').exists()).toBe(false)
    expect(one.field.find('[data-palette="nothing-icon"]').exists()).toBe(false)
  })
})

describe('the spinner of the search field', () => {
  it('turns while the meaning of the query is out and stops once it answers', async () => {
    const meaning = createDeferred<readonly SearchResult[]>()
    const core: SearchDeps = {
      searchNames: async () => [],
      search: async (_query, mode) => (mode === 'meaning' ? meaning.promise : [noteResult]),
    }
    const search = useSearch(core, words, { wait: now })
    const commands = createCommandPalette({
      core: { searchNames: async () => [], listVaults: async () => ({ vaults: [], showing: '' }) },
      words,
      getTarget: () => inFront,
      knows: { getTitle: () => '', getTabAt: () => null },
      lists: { getStepGroups: () => [], applyItemPreview: () => undefined },
      runs: runSupport(),
      getCommands: createAppCommands,
    })
    const field = mount(CommandPalette, {
      props: {
        commands,
        search,
        doing: { writeMessage: vi.fn(), registry } as unknown as CommandDeps,
        getTarget: () => inFront,
        places: {},
        runChoice: vi.fn(),
        picker: createPickerSession(),
      },
      global: { stubs: { Palette: true } },
    })
    search.setOpen(true)
    const typed = search.setTyped('reef')
    await flushPromises()

    expect(field.findComponent(Palette).props('isBusy')).toBe(true)

    meaning.answer([])
    await typed
    await flushPromises()

    expect(field.findComponent(Palette).props('isBusy')).toBe(false)
  })
})

describe('a question of a plugin', () => {
  it('opens the palette over its row, and answers with the row chosen, not a command', async () => {
    const { field, picker, choose, runChoice } = await mountField({}, '')
    const choosing = picker.selectOption({
      title: 'Level',
      options: [{ value: 'high', title: 'High' }],
    })
    await flushPromises()

    const palette = field.findComponent(Palette)
    expect(palette.props('words')).toMatchObject({ placeholder: 'Search', crumb: 'Level' })
    expect(palette.props('words')?.heading).toBeUndefined()
    expect(palette.props('groups')?.[0]?.items.map((one) => one.id)).toEqual(['high'])

    await choose('high', 'high')

    await expect(choosing).resolves.toBe('high')
    expect(runChoice).not.toHaveBeenCalled()
  })

  it('leaves the question with undefined when the palette is dismissed', async () => {
    const { field, picker } = await mountField({}, '')
    const asking = picker.promptText({ title: 'Owner' })
    await flushPromises()

    field.findComponent(Palette).vm.$emit('dismiss')

    await expect(asking).resolves.toBeUndefined()
  })
})

describe('a text question of a plugin', () => {
  it('starts with the default typed, the question as placeholder and step, and no row', async () => {
    const { field, picker } = await mountField({}, '')
    const asking = picker.promptText({ title: 'Kickoff · Name', value: 'Meeting 2' })
    await flushPromises()

    const palette = field.findComponent(Palette)
    expect(palette.props()).toMatchObject({
      modelValue: 'Meeting 2',
      words: { placeholder: 'Kickoff · Name', crumb: 'Kickoff · Name' },
      groups: [],
    })

    picker.dismiss()
    await asking
  })

  it('answers with the text typed when the palette submits', async () => {
    const { field, picker } = await mountField({}, '')
    const asking = picker.promptText({ title: 'Kickoff · Name', value: 'Meeting' })
    await flushPromises()

    const palette = field.findComponent(Palette)
    palette.vm.$emit('update:modelValue', 'Retro')
    palette.vm.$emit('submit', 'Retro')

    await expect(asking).resolves.toBe('Retro')
  })
})

describe('the icon of a vault in the list of vaults', () => {
  const vault = (id: string, name: string) => ({
    id,
    name,
    path: `/vaults/${id}`,
    isMissing: false,
    isReadOnly: false,
  })

  async function mountVaults() {
    const search = useSearch({ searchNames: async () => [], search: async () => [] }, words, {
      wait: now,
      getTarget: () => inFront,
      menu: { getEntries: () => [] },
    })
    const commands = createCommandPalette({
      core: {
        searchNames: async () => [],
        listVaults: async () => ({
          vaults: [vault('boxes', '📦 Hare Krishna 2'), vault('heat', 'Heat')],
          showing: 'heat',
        }),
      },
      words,
      getTarget: () => inFront,
      knows: { getTitle: () => '', getTabAt: () => null },
      lists: { getStepGroups: () => [], applyItemPreview: () => undefined },
      runs: runSupport(),
      getCommands: createAppCommands,
    })
    commands.palette.setOpen(true)
    commands.palette.startCommand('app:vault.open', inFront)
    await flushPromises()
    const field = mount(CommandPalette, {
      props: {
        commands,
        search,
        doing: { writeMessage: vi.fn(), registry } as unknown as CommandDeps,
        getTarget: () => inFront,
        places: {},
        runChoice: vi.fn(),
        picker: createPickerSession(),
      },
      global: {
        stubs: {
          Palette: {
            template:
              '<div><span v-for="id in [\'boxes\', \'heat\']" :key="id" :data-row="id"><slot name="icon" :id="id" /></span></div>',
          },
        },
      },
    })
    return { commands, field }
  }

  it('is the emoji its name starts with, and the row is named by the rest of it', async () => {
    const { commands, field } = await mountVaults()

    expect(commands.view.groups.value[0]?.items.map((one) => one.title)).toStrictEqual([
      'Hare Krishna 2',
      'Heat',
    ])
    const row = field.get('[data-row="boxes"]')
    expect(row.get('.command-emoji').text()).toBe('📦')
    expect(row.find('svg').exists()).toBe(false)
  })

  it('is the folder where the name starts with no emoji', async () => {
    const { field } = await mountVaults()

    const row = field.get('[data-row="heat"]')
    expect(row.find('.command-emoji').exists()).toBe(false)
    expect(row.find('svg').exists()).toBe(true)
  })
})
