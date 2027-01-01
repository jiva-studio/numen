import type { Component } from 'vue'
import type { NoteTabState } from './noteTab'
import type { Disposable } from './types'

// ViewRegistration declares a view another plugin mounts by its capability, without knowing which
// plugin draws it. The manifest lists the capability under `contributes.viewCapabilities`, only one
// plugin draws a capability, and the plugin holds the permissions its context gives the view
// (note-editor: vault:read and vault:write; vault-summary: vault:read). The kind `conversation` takes
// the context of its contract, and a kind named after the plugin that draws it, `<plugin id>.<name>`, an
// object the two plugins agree on. Otherwise `register.addView` throws.
export interface ViewRegistration {
  readonly capability: string
  readonly component: Component
}

// ViewContexts is what a view of each capability is passed when it is mounted.
export interface ViewContexts {
  readonly 'vault-summary': VaultSummaryContext
  readonly 'note-editor': NoteEditorContext
}

// ViewCapability names a kind of view whose context the SDK defines, which one plugin draws and another mounts.
export type ViewCapability = keyof ViewContexts

// MountedView is a view of another plugin drawn into an element of the plugin that mounted it.
// Disposing it removes the view and releases what the view holds.
export interface MountedView extends Disposable {
  // Moves the keyboard into the view, where the view takes it.
  focus(): void
}

// VAULT_SUMMARY is the capability of a view shown next to a vault on the list a window offers to
// choose from, such as what the vault has due today. A window mounts one for each vault on its list.
export const VAULT_SUMMARY = 'vault-summary'

// VaultSummaryContext is what a window passes the vault summary view it mounts.
export interface VaultSummaryContext {
  readonly vault: string
}

// NOTE_EDITOR is the capability of a view that shows one note of the vault and edits it.
export const NOTE_EDITOR = 'note-editor'

// NoteEditorContext is what a plugin or a window passes the note editor view it mounts.
export interface NoteEditorContext {
  readonly path: string
  // A view can project the open note to a range of its text.
  readonly createNoteView?: (note: NoteTabState) => NoteTabState
}

// NoteEditorViewProps is what the host passes the view of NOTE_EDITOR: the context of the mount, and
// the host's store of the note at its path, the same state a note tab is passed. The host writes
// unsaved text when the window quits and holds it when the file was removed.
export interface NoteEditorViewProps {
  readonly context: NoteEditorContext
  readonly state: NoteTabState
}

// SettingsViewRegistration registers a component the plugin's settings page mounts. The manifest
// declares, under `settingsViews` with the same id, its title.
export interface SettingsViewRegistration {
  readonly id: string
  readonly component: Component
}

// SlotViewRegistration registers a component a slot draws. The manifest places it, as an entry
// `{ "slot", "view" }` of `contributes.slots` with the same id, in the slots it is drawn in.
export interface SlotViewRegistration {
  readonly id: string
  readonly component: Component
}
