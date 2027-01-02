export type { Disposable, TextRange, AppInfo } from './types'
export type { ReaderRegistration, ReaderHandle, ReaderTabState } from './readers'
export type { SettingsViewRegistration, SlotViewRegistration } from './views'
export type {
  TabTarget,
  TabPlacement,
  TabKindIdentity,
  TabKindPresentation,
  TabKindLifecycle,
  TabKindInput,
  TabKindFiles,
  TabKindRegistration,
} from './tabKind'
export type { CommandNote, CommandRegistration } from './commands'
export type { VaultChangeEvent, FileSelectEvent, PluginEvents } from './events'
export type {
  PluginLifecycle,
  Subscriptions,
  OpenExternalErrorCode,
  LegalDocument,
  PluginIdentity,
  PluginRegistrations,
  EditorSettings,
  PluginSettings,
  PluginLicenses,
  PluginTabs,
  PluginVault,
  PluginUi,
  PluginWork,
  PluginContext,
  HostServices,
} from './context'
export type { JsonValue, JsonObject } from './json'
export type { WikilinkChoice, EditorHandle, NoteTabState, NoteText } from './noteTab'
export { definePlugin } from './plugin'
export { getFileName, getFileStem, getRenamedPath, isNotePath, NOTE_TYPE } from './workspace'
export { getImageType, getImageExtension, getWikiImagePath } from './images'
export type {
  NoteRef,
  NoteType,
  NoteHeading,
  NoteRelation,
  LinkDirection,
  LinkMarker,
  RelatedNote,
  NoteGraph,
  VaultNotes,
  NoteConnectionRole,
  LinkRole,
  NoteConnectionSide,
  NoteConnection,
  RelationJoin,
  RelatedNoteRequest,
  Backlink,
  RelationError,
  VaultRelations,
  TextLink,
  FilePlacement,
  OpenFileOptions,
  MessageWriter,
  WorkspaceWindow,
  WorkspaceDragged,
  WorkspaceFiles,
  WorkspaceMessages,
  WorkspaceIcons,
  WorkspaceHost,
  VaultEntry,
  VaultAttachments,
  VaultFiles,
  FileText,
  FileFailure,
  PathRename,
} from './workspace'
export { VAULT_SUMMARY, NOTE_EDITOR } from './views'
export type {
  ViewRegistration,
  ViewContexts,
  ViewCapability,
  MountedView,
  VaultSummaryContext,
  NoteEditorContext,
  NoteEditorViewProps,
} from './views'
export { isUnsavedBuffersError, UnsavedBuffersError } from './buffers'
export type {
  UnsavedBuffer,
  BufferEditor,
  BufferState,
  OpenBuffer,
  BufferHost,
} from './buffers'
export type {
  Selector,
  TextSegment,
  TextVersionId,
  TextVersion,
  LiveText,
  TextErrorCode,
  VaultTexts,
} from './texts'
export { SEARCH_PROBLEM_TEXTS } from './search'
export type {
  ExtensionStats,
  IndexStats,
  IndexStatsErrorCode,
  SearchHit,
  SearchHost,
} from './search'
export type {
  HistoryChange,
  HistoryErrorCode,
  HistoryHost,
  HistoryKind,
  HistoryQuery,
  HistorySource,
  RestoreErrorCode,
  UndoChangeSetOutcome,
} from './history'
export type {
  ConnectionErrorCode,
  ConnectionError,
  ConnectionPreferredRow,
  ConnectionCallOptions,
  ConnectionRowField,
  ConnectionRow,
  ConnectionRowOption,
  ConnectionRowOptionsRequest,
  ConnectionHost,
} from './connections'
export type { DialogOptions, DialogHandle, DialogHost, SaveTextOptions, SavedText } from './dialogs'
export type { Severity, NoticeTask, NoticeHost } from './notices'
export type {
  PickerItem,
  PickerOptions,
  PromptTextOptions,
  ChoiceOption,
  SelectOptionOptions,
  PickerHost,
} from './picker'
export type { PluginTaskStatus, TaskHost } from './tasks'
export type { PluginProcess, LeaseHolder, ProcessHost } from './processes'
export type { LogLevel, LogEntry, LogWrite, LogHost } from './logs'
export type {
  BackgroundTaskState,
  BackgroundTaskProgress,
  BackgroundTaskAllowed,
  BackgroundTask,
  BackgroundTaskHost,
} from './backgroundTasks'
export { SETTINGS_IDENTITY_PAGE, SETTINGS_OPEN_COMMAND } from './health'
export type { HealthItem, HealthHost } from './health'
export { isSharedCommand, SHARED_COMMANDS, APP_KEYBINDINGS } from './commands'
export type {
  CommandTarget,
  CommandItem,
  CommandAnswers,
  CommandWarns,
  CommandsHost,
  SharedCommandArgument,
  SharedCommand,
  AppKeybinding,
} from './commands'
export {
  SLOT,
  WHEN_VARIABLES,
  createSlotMenu,
  useSlotMenu,
  MENU_HOLD_MS,
  useSlotLoading,
  createSlotLoading,
  provideSlotLoading,
  SLOT_LOADING_CAP_MS,
  SLOT_LOADING_KEY,
} from './slots'
export type {
  SlotName,
  SlotPlace,
  SlotEntryKey,
  SlotCommand,
  SlotView,
  SlotSubmenu,
  SlotSeparator,
  SlotItem,
  SlotHost,
  CommandItemLists,
  SlotMenuWords,
  SlotMenuPick,
  SlotMenu,
  SlotMenuRequest,
  SlotMenuOptions,
  SlotMenuChoice,
  SlotMenuState,
  SlotLoadingHost,
  SlotLoadingClock,
  SlotLoadingDeps,
  SlotLoading,
  SlotLoadingEntry,
} from './slots'
export type { VaultFlagsHost } from './vaultFlags'
export type {
  CloudVaultSummary,
  VaultSummary,
  VaultsState,
  VaultsHost,
  WindowState,
  WindowHost,
} from './window'
export type { DroppedData, DropRegistration, DropHost, DropRegistry } from './drops'
export { editorLivePreview, editorNotePath } from './editorExtensions'
export type {
  EditorRenderInput,
  EditorRenderer,
  EditorWidget,
  EditorExtensionRegistration,
  EditorExtensionEntry,
  EditorExtensionHost,
  EditorExtensionRegistry,
} from './editorExtensions'
export { createApi, createErrorText, NOT_SERVED, NOT_STARTED, UNAVAILABLE } from './api'
export type { Api, ApiError } from './api'
export {
  asFailure,
  asValue,
  formatErrorMessage,
  ReportedError,
  type ErrorCode,
  type Failure,
  type Result,
} from '@numen/result'
export { formatFingerprint, getBytesQuery, getRelationErrorWords } from './errors'
export { isWebAddress } from './webAddress'
export { resolveAddress, type AddressSource } from './media'
