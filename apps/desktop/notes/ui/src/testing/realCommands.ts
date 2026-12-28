/**
 * A window of commands built from the real pieces: the plugin host with the slots and keybindings
 * the manifests of the plugins declare, the palette model, the runner and the handler table. Only
 * the edge is a double: the navigation of a tab and the events the core is notified of.
 */
import { ref } from 'vue'
import { isModalOpen, runInBackground } from '@numen/ui'
import { readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import {
  createPluginHost,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type DeclaredSlotEntry,
  type PluginHost,
} from '@numen/plugin-host'
import {
  createCommandDeps,
  createPickerSession,
  createSearchRequests,
  createWindowPalette,
  runSupport,
  type createNoteLookup,
  type PaletteLists,
} from '@/features/command-palette'
import {
  createCommandRegistry,
  type CommandRegistry,
  type CommandTarget,
  type Notes,
  type RunSupport,
} from '@/shared/model/command'
import type { Command } from '@/entities/command'
import type { FileKind } from '@/entities/file'
import { createEmitter } from '@/shared/api/emitter'
import type { SettingsStore } from '@/entities/settings'
import type { WindowTabs } from '@/entities/tab'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { useDeclaredCommands, watchCommandLists } from '@/features/plugin-commands'
import { createSearchMenu, createWindowSlots } from '@/features/plugin-host'
import { createPluginCommands, createPluginPalette } from '@/app/window/createPluginPalette'
import { createAppKeyRunner, createKeyHandler, syncKeybindings } from '@/features/hotkeys'
import { collectFeatureCommands } from '@/app/window/createFeatureCommands'
import { WORDS } from '@/shared/ui/words'
import { createNoteWriter } from '@/entities/note'
import { createVaultListReader, useCloudVaults } from '@/entities/vault'
import { createAppCommands } from './appCommands'
import { createAnsweredApi } from './coreAnswers'

/** The calls of a window whose core answers none. */
const api = createAnsweredApi({})

export interface ManifestKeybinding {
  readonly key: string
  readonly command: string
  readonly values?: Readonly<Record<string, string>>
  readonly when?: string
}

interface ManifestSlot {
  readonly slot: string
  readonly command?: string
  readonly values?: Readonly<Record<string, string>>
}

export interface PluginManifest {
  readonly id: string
  readonly contributes: {
    readonly slots?: readonly (ManifestSlot & { readonly icon?: string })[]
    readonly keybindings?: readonly ManifestKeybinding[] | undefined
  }
}

const PLUGINS_DIRECTORY = resolve(import.meta.dirname, '../../../../../../plugins')

/** The manifest of the plugin in the folder, read from its JSON file. */
export const readManifest = (folder: string): PluginManifest =>
  JSON.parse(
    readFileSync(resolve(PLUGINS_DIRECTORY, folder, 'manifest.json'), 'utf8'),
  ) as PluginManifest

/** The manifests of every plugin of the repository. */
export const readAllManifests = (): readonly PluginManifest[] =>
  readdirSync(PLUGINS_DIRECTORY, { withFileTypes: true })
    .filter((one) => one.isDirectory())
    .flatMap((one) => {
      try {
        return [readManifest(one.name)]
      } catch {
        return []
      }
    })

/** The note every run is over; its name is invented. */
export const NOTE: CommandTarget = {
  tab: '',
  kind: null,
  path: 'Tides.md',
  file: 'Tides.md',
  title: 'Tides',
  vault: { id: 'sea', name: 'Sea' },
  isReady: true,
}

export interface RealWindowParts {
  readonly manifests: readonly PluginManifest[]
  readonly navigateTab: (kind: string, path: string) => Promise<void>
  readonly emitEvent?: (event: string) => void
}

/** The values of the window a condition reads; a test sets them before a key. */
export const windowValues = { 'window.isFieldFocused': false, 'window.isPaletteOpen': false }

const toSlotEntries = (manifests: readonly PluginManifest[]): DeclaredSlotEntry[] =>
  manifests.flatMap((manifest) =>
    (manifest.contributes.slots ?? []).map((one) => {
      const { icon: _icon, ...entry } = one
      return { pluginId: manifest.id, ...entry }
    }),
  )

const createHost = (
  parts: RealWindowParts,
  declaredCommands: ReturnType<typeof useDeclaredCommands>,
): PluginHost => {
  const entries = toSlotEntries(parts.manifests)
  const slots = createWindowSlots({
    declaredCommands,
    facts: { getAppCommands: () => createAppCommands(), getValues: () => windowValues },
    writeIssue: () => undefined,
  })
  const host = createPluginHost({
    window: { ...NO_WINDOW, target: 'desktop.notes' },
    plugins: NO_PLUGINS,
    commands: { ...NO_COMMANDS, ...slots.hostDeps.commands },
    slots: { ...NO_SLOTS, ...slots.hostDeps.slots, getSlotEntries: () => entries },
    kinds: { ...NO_KINDS, registerKind: () => () => undefined },
    tabs: { ...NO_TABS, openTab: () => Promise.resolve('tab-1') },
    vault: NO_VAULT,
    work: NO_WORK,
  })
  for (const manifest of parts.manifests) {
    host.keybindings.registerKeybindings(manifest.id, manifest.contributes.keybindings ?? [])
  }
  return host
}

const toOptions = (options: object): ComposeOptions => options as ComposeOptions

/** What the commands of the test window are made from. */
interface ComposeOptions {
  readonly windowTabs: WindowTabs
  readonly getTarget: () => CommandTarget
  readonly knows: ReturnType<typeof createNoteLookup>
  readonly paletteLists: PaletteLists
  readonly runs: RunSupport
  readonly registry: CommandRegistry
  readonly reached: Notes
  readonly settings: Pick<SettingsStore, 'changes' | 'read' | 'state'>
  readonly writeMessage: MessageWriter
  readonly pluginHost: PluginHost
  readonly settingPalette: {
    getCommands(): readonly Command[]
    choose(command: string, item: string): Promise<void>
  }
  readonly declaredCommands: ReturnType<typeof useDeclaredCommands>
  readonly itemLists: {
    readFileKinds(paths: readonly string[]): Promise<ReadonlyMap<string, FileKind>>
  }
  readonly emitEvent?: ((event: string) => void) | undefined
}

function composeCommands(options: ComposeOptions, appCommands: readonly Command[]) {
  const { pluginHost, registry, declaredCommands, writeMessage, settings, windowTabs, getTarget } =
    options
  const searchRequests = createSearchRequests()
  const commandDeps = createCommandDeps({
    windowTabs: options.windowTabs,
    reached: options.reached,
    settingPalette: options.settingPalette,
    runs: options.runs,
    registry,
    writeMessage,
    navigation: { search: searchRequests.request },
    emitEvent: options.emitEvent,
  })
  const pluginPalette = createPluginPalette({
    pluginHost,
    commandDeclarations: declaredCommands,
    plugin: createPluginCommands({
      pluginHost,
      commandDeclarations: declaredCommands,
      itemLists: options.itemLists,
      registry,
    }),
    commandDeps,
    appCommands,
    getTarget,
    windowSettings: { settingPalette: options.settingPalette, paletteLists: options.paletteLists },
  })
  const { search, commands, paletteSwitch, runs } = createWindowPalette({
    commandDeps,
    getTarget,
    knows: options.knows,
    plugin: pluginPalette.plugin,
    searchRequests,
    searchOptions: { menu: createSearchMenu(pluginHost.slots) },
    vaultLists: {
      listVaults: createVaultListReader({
        vaults: api.vault.vaults,
        getShownVault: api.window.shownVault.getShownVault,
      }),
    },
    searchCore: api.vault.search,
  })
  watchCommandLists(
    {
      commandDeclarations: declaredCommands,
      writeMessage,
      plugins: settings.state.plugins,
      changes: settings.changes,
    },
    commands.palette.open,
  )
  syncKeybindings(
    pluginHost.keybindings,
    declaredCommands.contributions.keybindings,
    settings.state.plugins,
  )
  const onKeyDown = createKeyHandler({
    windowTabs,
    getTarget,
    handleShortcut: pluginPalette.plugin.pluginCommands.handleShortcut,
    isModalOpen,
    runApp: createAppKeyRunner({
      toggleSearch: paletteSwitch.toggleSearch,
      toggleCommands: paletteSwitch.toggleCommands,
      runCommand: runs.runCommand,
      runWithValues: runs.runWithValues,
      getTarget,
    }),
  })
  return {
    palette: search,
    commands,
    commandDeps,
    pluginRuns: { items: pluginPalette.sources.items, runCommandToEnd: runs.runCommandToEnd },
    runChoice: runs.runChoice,
    onKeyDown,
  }
}

/** The commands of a window over the note, whose tab navigation is `parts.navigateTab`. */
export function createRealWindow(parts: RealWindowParts) {
  const messages: string[] = []
  const registry = createCommandRegistry()
  const declaredCommands = useDeclaredCommands({
    registry,
    list: () => Promise.resolve({ commands: [], slots: [] }),
    run: api.plugins.declaredCommands.runDeclaredCommand,
    listItems: () => Promise.resolve([]),
  })
  const pluginHost = createHost(parts, declaredCommands)
  const options = {
    emitEvent: parts.emitEvent,
    windowTabs: {
      panes: {
        onKeyPress: () => false,
        closeTab: () => Promise.resolve(true),
        discardTab: () => undefined,
      },
      tabs: {
        navigateTab: parts.navigateTab,
        openTabOfKind: () => Promise.resolve(),
        tabs: { value: [] },
        getTab: () => undefined,
      },
    },
    getTarget: () => NOTE,
    knows: { getTitle: () => '', getTabAt: () => null },
    paletteLists: { getStepGroups: () => [], applyItemPreview: () => undefined },
    runs: runSupport(),
    registry,
    reached: {
      getTabAt: () => null,
      getPath: (id: string) => id,
      isAsking: () => false,
      flushPending: () => Promise.resolve(),
      close: () => undefined,
      openFile: () => undefined,
    },
    settings: {
      changes: createEmitter(),
      state: { plugins: ref([]) },
      read: { getCommittedSetting: () => undefined },
    },
    writeMessage: (text: string) => messages.push(text),
    pluginHost,
    settingPalette: { getCommands: () => [], choose: () => Promise.resolve() },
    declaredCommands,
    itemLists: { readFileKinds: () => Promise.resolve(new Map()) },
  }
  const noLinks = {
    tabs: [],
    windows: [],
    linkTabs: () => undefined,
    unlinkTab: () => undefined,
    getGroupOf: () => null,
  }
  const features = collectFeatureCommands(
    {
      notes: {
        files: api.vault.file,
        renameNote: api.vault.note.renameNote,
        making: createNoteWriter(
          { createNote: api.vault.note.createNote, relations: api.vault.relations },
          () => undefined,
        ),
        notes: options.reached,
        navigator: {
          travel: () => Promise.resolve(),
          leave: () => Promise.resolve(),
          getOpeningNote: () => '',
          showTab: (kind, path) => runInBackground(parts.navigateTab(kind, path), () => undefined),
        },
        writeMessage: options.writeMessage,
      },
      files: {
        files: api.vault.file,
        downloads: api.vault.downloads,
        notes: options.reached,
        writeMessage: options.writeMessage,
      },
      vaults: {
        vaults: api.vault.vaults,
        clearTrash: api.vault.file.emptyTrash,
        cloud: {
          known: useCloudVaults(api.vault.remoteVaults),
          remote: api.vault.remoteVaults,
          ask: createPickerSession(),
        },
        tabsHold: { pause: () => Promise.resolve(), resume: () => undefined },
        setVaultName: () => undefined,
        reload: () => undefined,
        writeMessage: options.writeMessage,
      },
      tabs: {
        tabLinks: noLinks,
        tabs: { getTabs: () => [], getKind: () => undefined, isLinkable: () => false },
        moves: {
          isTabAsking: () => false,
          detachTabInPlace: () => undefined,
          moveTab: () => undefined,
        },
      },
      versions: {
        runDeclaredHandler: api.plugins.declaredCommands.runDeclaredHandler,
        listItems: () => Promise.resolve([]),
        writeMessage: options.writeMessage,
      },
      plugins: { enablePlugin: () => Promise.resolve(), writeMessage: options.writeMessage },
    },
    WORDS,
  )
  registry.registerAll(features.handlers)
  const used = composeCommands(toOptions(options), features.commands)
  return { pluginHost, messages, used }
}
