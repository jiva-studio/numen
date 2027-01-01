import type { CommandNote, CommandRegistration } from '../commands'
import type {
  EditorSettings,
  HostServices,
  LegalDocument,
  OpenExternalErrorCode,
  PluginContext,
  PluginRegistrations,
  PluginTabs,
  PluginUi,
  PluginVault,
  PluginWork,
} from '../context'
import type { FileSelectEvent, PluginEvents, VaultChangeEvent } from '../events'
import type { JsonValue } from '../json'
import type { ReaderRegistration } from '../readers'
import type { TabKindRegistration } from '../tabKind'
import type { AppInfo, Disposable } from '../types'
import type { SettingsViewRegistration, SlotViewRegistration } from '../views'
import type { BufferHost } from '../buffers'
import type { NoticeHost } from '../notices'
import type { DialogHost } from '../dialogs'
import type { PickerHost } from '../picker'
import type { VaultTexts } from '../texts'
import type { HistoryHost } from '../history'
import type { SearchHost } from '../search'
import type {
  VaultAttachments,
  VaultFiles,
  VaultNotes,
  VaultRelations,
  WorkspaceHost,
} from '../workspace'
import { asFailure, asValue, type Failure, type Result } from '@numen/result'
import { isWebAddress } from '../webAddress'
import type { MountedView, ViewCapability, ViewContexts, ViewRegistration } from '../views'
import type { DropRegistration } from '../drops'
import type { EditorExtensionRegistration } from '../editorExtensions'
import { createMockNoticeHost } from './mockNotices'
import {
  createMockBackgroundTaskHost,
  createMockCommandsHost,
  createMockHealthHost,
  createMockLogHost,
  createMockProcessHost,
  createMockSlotHost,
  createMockVaultsHost,
  createMockWindowHost,
  type MockBackgroundTaskHost,
  type MockCommandsHost,
  type MockHealthHost,
  type MockLogHost,
  type MockProcessHost,
  type MockSlotHost,
  type MockVaultsHost,
  type MockWindowHost,
} from './mockWindowHosts'

// MockMountedView records one mountView call of a plugin under test, and whether its view was disposed.
export interface MockMountedView {
  readonly capability: string
  readonly element: HTMLElement
  readonly context: object
  isDisposed: boolean
  focusCount: number
}

// MockPluginUi is the window part of mock host services, with the hosts a test sets and reads back.
export interface MockPluginUi extends PluginUi {
  readonly commands: MockCommandsHost
  readonly slots: MockSlotHost
  readonly window: MockWindowHost
}

export interface MockPluginVault extends PluginVault {
  readonly vaults: MockVaultsHost
}

export interface MockPluginWork extends PluginWork {
  readonly backgroundTasks: MockBackgroundTaskHost
  readonly processes: MockProcessHost
  readonly logs: MockLogHost
}

// MockPluginContextInit is what a test gives a mock plugin context: who the plugin is and the
// settings and licenses it starts with.
export interface MockPluginContextInit {
  readonly pluginId?: string
  readonly target?: string
  readonly app?: AppInfo
  readonly legal?: readonly LegalDocument[]
  readonly initialSettings?: Record<string, JsonValue>
  readonly initialEditorSettings?: EditorSettings
  readonly initialLicenses?: Record<
    string,
    boolean | { readonly isActive: boolean; readonly key?: string | undefined }
  >
}

// MockHostServicesInit is the services a test hands the plugin through mock host services.
export interface MockHostServicesInit {
  readonly resolveNote?: PluginVault['resolveNote']
  readonly workspace?: WorkspaceHost
  readonly notes?: VaultNotes
  readonly relations?: VaultRelations
  readonly files?: VaultFiles
  readonly attachments?: VaultAttachments
  readonly buffers?: BufferHost
  readonly texts?: VaultTexts
  readonly search?: SearchHost
  readonly history?: HistoryHost
  readonly notices?: NoticeHost
  readonly picker?: PickerHost
  readonly dialogs?: DialogHost
  readonly openTab?: PluginTabs['open']
  readonly navigateTab?: PluginTabs['navigate']
  readonly closeTab?: PluginTabs['close']
}

// MockPluginContext extends PluginContext with inspection and simulation methods.
export interface MockPluginContext extends PluginContext {
  readonly health: MockHealthHost
  getRegisteredReaders(): ReaderRegistration[]
  getRegisteredSettingsViews(): SettingsViewRegistration[]
  getRegisteredSlotViews(): SlotViewRegistration[]
  getOpenedAddresses(): string[]
  getRegisteredTabKinds(): TabKindRegistration[]
  getRegisteredCommands(): CommandRegistration[]
  getRegisteredViews(): ViewRegistration[]
  getRegisteredDropHandlers(): DropRegistration[]
  getRegisteredEditorExtensions(): EditorExtensionRegistration[]
  triggerCommand(
    commandId: string,
    note?: CommandNote,
    itemId?: string,
    values?: Readonly<Record<string, string>>,
  ): Promise<void>
  setSetting(key: string, value: JsonValue): void
  setEditorSettings(settings: EditorSettings): void
  setLicense(licenseId: string, isActive: boolean, key?: string): void
  dispose(): void
}

// MockHostServices extends HostServices with the hosts a test sets and reads back.
export interface MockHostServices extends HostServices {
  readonly ui: MockPluginUi
  readonly vault: MockPluginVault
  readonly work: MockPluginWork
  getMountedViews(): MockMountedView[]
  dispose(): void
}

function addDisposable(subscriptions: Disposable[], disposable: Disposable): Disposable {
  subscriptions.push(disposable)
  return disposable
}

function registerInList<T>(list: T[], item: T, subscriptions: Disposable[]): Disposable {
  list.push(item)
  return addDisposable(subscriptions, {
    dispose: () => {
      const idx = list.indexOf(item)
      if (idx !== -1) {
        list.splice(idx, 1)
      }
    },
  })
}

function addSetListener<T>(listeners: Set<T>, handler: T, subscriptions: Disposable[]): Disposable {
  listeners.add(handler)
  return addDisposable(subscriptions, {
    dispose: () => {
      listeners.delete(handler)
    },
  })
}

function notifyListener<T>(listener: (event: T) => void | Promise<void>, event: T): void {
  Promise.resolve(listener(event)).catch((error: unknown) => {
    queueMicrotask(() => {
      throw error
    })
  })
}

const DEFAULT_APP: AppInfo = { name: 'numen', version: '0.0.0-test', build: 1, platform: 'linux' }

const EMPTY_NOTE: CommandNote = {
  path: '',
  title: '',
  type: 'note',
  isFolder: false,
  others: [],
  tab: '',
}

function pickDefinedParts<T extends object>(parts: { [K in keyof T]: T[K] | undefined }): T {
  const picked: Partial<T> = {}
  for (const key of Object.keys(parts) as (keyof T)[]) {
    const value = parts[key]
    if (value !== undefined) picked[key] = value
  }
  return picked as T
}

// createMockPluginContext builds a controllable plugin context for unit tests.
export function createMockPluginContext(initialValues?: MockPluginContextInit): MockPluginContext {
  const init = initialValues ?? {}
  const readers: ReaderRegistration[] = []
  const settingsViews: SettingsViewRegistration[] = []
  const slotViews: SlotViewRegistration[] = []
  const openedAddresses: string[] = []
  const tabKinds: TabKindRegistration[] = []
  const commands: CommandRegistration[] = []
  const views: ViewRegistration[] = []
  const drops: DropRegistration[] = []
  const editorExtensions: EditorExtensionRegistration[] = []
  const settings = new Map<string, JsonValue>(Object.entries(init.initialSettings ?? {}))
  const settingListeners = new Map<string, Set<(val: JsonValue) => void>>()
  const licenses = new Map<string, { isActive: boolean; key?: string | undefined }>(
    Object.entries(init.initialLicenses ?? {}).map(([id, entry]) =>
      typeof entry === 'boolean' ? [id, { isActive: entry }] : [id, { ...entry }],
    ),
  )
  const licenseListeners = new Map<string, Set<(isActive: boolean) => void>>()
  const subscriptions: Disposable[] = []
  let editorSettings: EditorSettings | undefined = init.initialEditorSettings
  const editorListeners = new Set<(settings: EditorSettings) => void>()

  const register: PluginRegistrations = {
    addReader: (registration) => registerInList(readers, registration, subscriptions),
    addSettingsView: (registration) => registerInList(settingsViews, registration, subscriptions),
    addSlotView: (registration) => registerInList(slotViews, registration, subscriptions),
    addTabKind: <State extends object>(registration: TabKindRegistration<State>) =>
      registerInList(tabKinds, registration, subscriptions),
    addCommand: (registration) => registerInList(commands, registration, subscriptions),
    dropHandler: (registration) => registerInList(drops, registration, subscriptions),
    addEditorExtension: (registration) =>
      registerInList(editorExtensions, registration, subscriptions),
    addView: (registration) => registerInList(views, registration, subscriptions),
  }

  const getSettingValue = <T extends JsonValue = JsonValue>(key: string): T | undefined =>
    settings.get(key) as T | undefined

  const onSettingChange = <T extends JsonValue = JsonValue>(
    key: string,
    handler: (value: T) => void,
  ): Disposable => {
    let listeners = settingListeners.get(key)
    if (!listeners) {
      listeners = new Set()
      settingListeners.set(key, listeners)
    }
    return addSetListener(listeners, handler as (val: JsonValue) => void, subscriptions)
  }

  const onLicenseChange = (licenseId: string, handler: (isActive: boolean) => void): Disposable => {
    let listeners = licenseListeners.get(licenseId)
    if (!listeners) {
      listeners = new Set()
      licenseListeners.set(licenseId, listeners)
    }
    return addSetListener(listeners, handler, subscriptions)
  }

  return {
    identity: {
      id: init.pluginId ?? 'test.plugin',
      target: init.target ?? 'desktop.notes',
      subscriptions,
      app: init.app ?? DEFAULT_APP,
      legal: init.legal ?? [],
      openExternal(url: string): Promise<Result<null, Failure<OpenExternalErrorCode>>> {
        if (!isWebAddress(url)) {
          return Promise.resolve(
            asFailure({ error: 'notWebAddress', message: `not a web address: ${url}` }),
          )
        }
        openedAddresses.push(url)
        return Promise.resolve(asValue(null))
      },
    },
    register,
    settings: {
      get: getSettingValue,
      onChange: onSettingChange,
      getEditor: () => editorSettings,
      onEditorChange: (handler) => addSetListener(editorListeners, handler, subscriptions),
    },
    licenses: {
      has: (licenseId) => licenses.get(licenseId)?.isActive ?? false,
      getKey: (licenseId) => licenses.get(licenseId)?.key,
      onChange: onLicenseChange,
    },
    health: createMockHealthHost(),

    setSetting(key: string, value: JsonValue): void {
      settings.set(key, value)
      const listeners = settingListeners.get(key)
      if (listeners) {
        for (const listener of listeners) {
          listener(value)
        }
      }
    },

    setEditorSettings(next: EditorSettings): void {
      editorSettings = next
      for (const listener of editorListeners) listener(next)
    },

    setLicense(licenseId: string, isActive: boolean, key?: string): void {
      const previous = licenses.get(licenseId)?.isActive ?? false
      licenses.set(licenseId, { isActive, key })
      if (previous !== isActive) {
        const listeners = licenseListeners.get(licenseId)
        if (listeners) {
          for (const listener of listeners) {
            listener(isActive)
          }
        }
      }
    },

    getRegisteredReaders(): ReaderRegistration[] {
      return [...readers]
    },

    getRegisteredSettingsViews(): SettingsViewRegistration[] {
      return [...settingsViews]
    },

    getRegisteredSlotViews(): SlotViewRegistration[] {
      return [...slotViews]
    },

    getOpenedAddresses(): string[] {
      return [...openedAddresses]
    },

    getRegisteredTabKinds(): TabKindRegistration[] {
      return [...tabKinds]
    },

    getRegisteredCommands(): CommandRegistration[] {
      return [...commands]
    },

    getRegisteredViews(): ViewRegistration[] {
      return [...views]
    },

    getRegisteredDropHandlers(): DropRegistration[] {
      return [...drops]
    },

    getRegisteredEditorExtensions(): EditorExtensionRegistration[] {
      return [...editorExtensions]
    },

    async triggerCommand(
      commandId: string,
      note?: CommandNote,
      itemId?: string,
      values: Readonly<Record<string, string>> = {},
    ): Promise<void> {
      const cmd = commands.find((c) => c.id === commandId)
      if (!cmd) {
        throw new Error(`Command not registered: ${commandId}`)
      }
      await cmd.handler(note ?? { ...EMPTY_NOTE }, itemId, values)
    },

    dispose(): void {
      while (subscriptions.length > 0) {
        const d = subscriptions.pop()
        d?.dispose()
      }
      settingListeners.clear()
      licenseListeners.clear()
      editorListeners.clear()
    },
  }
}

function createMockMountView(mounted: MockMountedView[]): PluginUi['mountView'] {
  return <C extends string>(
    capability: C,
    element: HTMLElement,
    viewContext: C extends ViewCapability ? ViewContexts[C] : object,
  ): MountedView => {
    const view: MockMountedView = {
      capability,
      element,
      context: viewContext,
      isDisposed: false,
      focusCount: 0,
    }
    mounted.push(view)
    return {
      focus: () => {
        view.focusCount++
      },
      dispose: () => {
        view.isDisposed = true
      },
    }
  }
}

function createMockTabs(init: MockHostServicesInit): PluginTabs {
  return {
    open: (kind, path) => {
      if (init.openTab) return init.openTab(kind, path)
      return Promise.resolve(`${kind}:${path ?? ''}`)
    },
    navigate: (kind, path) => {
      if (init.navigateTab) return init.navigateTab(kind, path)
      return Promise.resolve(`${kind}:${path}`)
    },
    close: init.closeTab ?? (() => undefined),
  }
}

// createMockHostServices builds controllable host services for unit tests, apart from any plugin
// context.
export function createMockHostServices(initialValues?: MockHostServicesInit): MockHostServices {
  const init = initialValues ?? {}
  const mounted: MockMountedView[] = []
  const vaultListeners = new Set<(event: VaultChangeEvent) => void | Promise<void>>()
  const fileSelectListeners = new Set<(event: FileSelectEvent) => void | Promise<void>>()
  const subscriptions: Disposable[] = []

  const events: PluginEvents = {
    onVaultChange: (handler) => addSetListener(vaultListeners, handler, subscriptions),
    onFileSelect: (handler) => addSetListener(fileSelectListeners, handler, subscriptions),
    emitVaultChange: (event) => {
      for (const listener of vaultListeners) notifyListener(listener, event)
    },
    emitFileSelect: (event) => {
      for (const listener of fileSelectListeners) notifyListener(listener, event)
    },
  }

  return {
    vault: {
      ...pickDefinedParts<Omit<PluginVault, 'vaults'>>({
        resolveNote: init.resolveNote,
        notes: init.notes,
        relations: init.relations,
        files: init.files,
        attachments: init.attachments,
        texts: init.texts,
        buffers: init.buffers,
      }),
      vaults: createMockVaultsHost(),
    },
    tabs: createMockTabs(init),
    ui: {
      ...pickDefinedParts<Pick<PluginUi, 'workspace' | 'picker' | 'dialogs'>>({
        workspace: init.workspace,
        picker: init.picker,
        dialogs: init.dialogs,
      }),
      notices: init.notices ?? createMockNoticeHost(),
      commands: createMockCommandsHost(),
      slots: createMockSlotHost(),
      window: createMockWindowHost(),
      vaultFlags: { setFlag: () => undefined },
      mountView: createMockMountView(mounted),
    },
    work: {
      backgroundTasks: createMockBackgroundTaskHost(),
      processes: createMockProcessHost(),
      logs: createMockLogHost(),
    },
    events,
    ...(init.search === undefined ? {} : { search: init.search }),
    ...(init.history === undefined ? {} : { history: init.history }),

    getMountedViews(): MockMountedView[] {
      return [...mounted]
    },

    dispose(): void {
      while (subscriptions.length > 0) {
        const d = subscriptions.pop()
        d?.dispose()
      }
      vaultListeners.clear()
      fileSelectListeners.clear()
    },
  }
}
