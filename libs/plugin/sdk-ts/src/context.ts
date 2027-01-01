import type { Failure, Result } from '@numen/result'
import type { BackgroundTaskHost } from './backgroundTasks'
import type { BufferHost } from './buffers'
import type { CommandRegistration } from './commands'
import type { CommandsHost } from './commands'
import type { ConnectionHost } from './connections'
import type { DialogHost } from './dialogs'
import type { DropHost, DropRegistration } from './drops'
import type { EditorExtensionHost, EditorExtensionRegistration } from './editorExtensions'
import type { PluginEvents } from './events'
import type { HealthHost } from './health'
import type { JsonValue } from './json'
import type { LogHost } from './logs'
import type { NoticeHost } from './notices'
import type { PickerHost } from './picker'
import type { ProcessHost } from './processes'
import type { ReaderRegistration } from './readers'
import type { HistoryHost } from './history'
import type { SearchHost } from './search'
import type { SlotHost } from './slots'
import type { TabKindRegistration } from './tabKind'
import type { TaskHost } from './tasks'
import type { VaultTexts } from './texts'
import type { AppInfo, Disposable } from './types'
import type { VaultFlagsHost } from './vaultFlags'
import type {
  MountedView,
  SettingsViewRegistration,
  SlotViewRegistration,
  ViewCapability,
  ViewContexts,
  ViewRegistration,
} from './views'
import type { VaultsHost, WindowHost } from './window'
import type {
  VaultAttachments,
  VaultFiles,
  VaultNotes,
  VaultRelations,
  WorkspaceHost,
} from './workspace'

// PluginLifecycle declares the activation and teardown hooks.
export interface PluginLifecycle {
  activate(plugin: PluginContext, host: HostServices): void | Promise<void>
  deactivate?(): void | Promise<void>
}

// Subscriptions is where a plugin keeps what is released when it stops. A plugin adds to it; only the host
// takes from it.
export interface Subscriptions {
  push(...disposables: Disposable[]): number
  readonly length: number
}

// OpenExternalErrorCode is why an address was not opened: it is not an http or https address, the window
// could not open it, or the plugin lacks the permission link:open.
export type OpenExternalErrorCode = 'notWebAddress' | 'openFailed' | 'permissionDenied'

// LegalDocument is a legal document of the plugin, such as its terms, kept on the web at an https address.
export interface LegalDocument {
  readonly id: string
  readonly title: string
  readonly url: string
}

// PluginIdentity is who the plugin is and where it runs.
export interface PluginIdentity {
  readonly id: string
  readonly target: string
  readonly subscriptions: Subscriptions
  readonly app: AppInfo
  // Opens an http or https address in the system browser. Any other address fails; a plugin without
  // the permission link:open (consent to open external links; it does not restrict requests the
  // plugin makes itself) is refused.
  openExternal(url: string): Promise<Result<null, Failure<OpenExternalErrorCode>>>
  readonly legal: readonly LegalDocument[]
  hasPermission?(permission: string): boolean
}

// PluginRegistrations is what a plugin adds to the window.
export interface PluginRegistrations {
  addReader(registration: ReaderRegistration): Disposable
  // Registers the component of the settings view the manifest declares under the same id.
  addSettingsView(registration: SettingsViewRegistration): Disposable
  // Registers the component of the view the manifest places under the same id in
  // `contributes.slots`, drawn in every slot the manifest places it in. An id the manifest places
  // nowhere throws.
  addSlotView(registration: SlotViewRegistration): Disposable
  addTabKind<State extends object>(registration: TabKindRegistration<State>): Disposable
  addCommand(registration: CommandRegistration): Disposable
  // Declares a view other plugins mount by its capability.
  addView(registration: ViewRegistration): Disposable
  // Declares the data dragged in from outside the window the plugin takes, where the host offers drops.
  dropHandler?(registration: DropRegistration): Disposable
  // Adds the editor extension the manifest declares under the same id in
  // `contributes.editor.extensions` to the note editor, where the host offers one. An id the manifest
  // does not declare throws.
  addEditorExtension?(registration: EditorExtensionRegistration): Disposable
}

// EditorSettings are the settings every editor of a plugin follows. They belong to the application, not to the plugin.
export interface EditorSettings {
  readonly lineNumbers: boolean
  readonly softWrap: boolean
}

export interface PluginSettings {
  get<T extends JsonValue = JsonValue>(key: string): T | undefined
  onChange<T extends JsonValue = JsonValue>(key: string, handler: (value: T) => void): Disposable
  // The editor settings of the application, read-only; undefined until the window has loaded its settings.
  getEditor(): EditorSettings | undefined
  // Calls the handler when the settings arrive and whenever either value changes.
  onEditorChange(handler: (settings: EditorSettings) => void): Disposable
}

// PluginLicenses reads and follows the licenses the plugin declares in its manifest.
export interface PluginLicenses {
  has(licenseId: string): boolean
  getKey(licenseId: string): string | undefined
  onChange(licenseId: string, handler: (isActive: boolean) => void): Disposable
}

// PluginTabs is how a plugin opens, moves and closes tabs.
export interface PluginTabs {
  open?(kind: string, at?: string): Promise<string> | void
  // Brings the most recently active tab of the kind to the front and navigates it to `path`; opens a tab of that kind at `path` when none is open.
  navigate?(kind: string, path: string): Promise<string> | void
  // Closes the tab as the person does: a tab whose text could not be saved stays open.
  close(id: string): void
}

// PluginVault is what a plugin reads and writes of the vault. A service the window does not offer is absent.
export interface PluginVault {
  // The path a name resolves to from a note in this vault, or an empty string.
  readonly resolveNote?: (from: string, name: string) => Promise<string>
  readonly notes?: VaultNotes
  readonly relations?: VaultRelations
  readonly files?: VaultFiles
  readonly attachments?: VaultAttachments
  readonly texts?: VaultTexts
  readonly buffers?: BufferHost
  readonly vaults?: VaultsHost
}

// PluginUi is the window a plugin draws in. The picker and the dialogs are left out where the window offers none.
export interface PluginUi {
  readonly workspace?: WorkspaceHost
  readonly window?: WindowHost
  readonly vaultFlags?: VaultFlagsHost
  readonly commands?: CommandsHost
  readonly slots: SlotHost
  readonly notices: NoticeHost
  readonly picker?: PickerHost
  readonly dialogs?: DialogHost
  readonly drops?: DropHost
  // Draws the view a plugin declares for `capability` into `element`, passed `context`. While no
  // plugin declares one the element stays empty, and the view is drawn once one does.
  // Any other kind takes the object its contract states, or the one the two plugins agree on.
  mountView<C extends string>(
    capability: C,
    element: HTMLElement,
    context: C extends ViewCapability ? ViewContexts[C] : object,
  ): MountedView
}

// PluginWork is the connections and the background work of the core, the plugins that run, and the application logs.
export interface PluginWork {
  readonly connections?: ConnectionHost
  readonly tasks?: TaskHost
  readonly backgroundTasks?: BackgroundTaskHost
  readonly processes?: ProcessHost
  readonly logs?: LogHost
}

// PluginContext is what an activated plugin owns: who it is, what it registers, its settings,
// its licenses and its health.
export interface PluginContext {
  readonly identity: PluginIdentity
  readonly register: PluginRegistrations
  readonly settings: PluginSettings
  readonly licenses: PluginLicenses
  readonly health?: HealthHost
}

// HostServices is what the host lends an activated plugin: the vault, the tabs, the window, the
// background work, the events, the search index and the history. The search index and the history
// are left out where the window offers none.
export interface HostServices {
  readonly vault: PluginVault
  readonly tabs: PluginTabs
  readonly ui: PluginUi
  readonly work: PluginWork
  readonly events: PluginEvents
  readonly editor?: EditorExtensionHost
  readonly search?: SearchHost
  readonly history?: HistoryHost
}
