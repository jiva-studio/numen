/**
 * Palette types: the context the commands run over. The `Command` type is in `entities/command`,
 * the engine in `shared/model/command`.
 *
 * This file defines types only. The commands the palette owns are `lib/commands/table.ts`, display
 * words are `locales/`, and the services
 * available while a command runs are `model/deps.ts`.
 */
import type { Ref } from 'vue'
import type { CloudVault, VaultList } from '@/entities/vault'
import type { NameMatch } from '@/entities/search'
import type { Notes, StepGroup } from '@/shared/model/command'

export type { StepRow } from '@/shared/model/command'

/**
 * What the commands ask of the application before anything is chosen. The `problem` of the cloud vaults is the reason
 * the provider gave for not listing them, empty when it did not refuse.
 */
export interface CommandsDeps {
  /** The names in the vault that match. */
  searchNames(query: string, limit: number, signal?: AbortSignal): Promise<readonly NameMatch[]>
  /** Every vault the installation holds, and which of them this window shows. */
  listVaults(): Promise<VaultList>
  readonly cloudVaults?: {
    readonly list: Readonly<Ref<readonly CloudVault[]>>
    readonly problem: Readonly<Ref<string>>
    refresh(): Promise<void>
  }
}

/**
 * The lists the window holds, and what it does with the entry under the keyboard
 * selection. A list is re-read every time the step is drawn, so its contents
 * may change while the step is open.
 */
export interface PaletteLists {
  /**
   * What this command offers now, in the groups it is drawn in. The words typed
   * come too: a list may hold a row made out of them.
   */
  getStepGroups(command: string, typed: string): readonly StepGroup[]
  /** The one the keyboard is standing on, and nothing where it relies on none. */
  applyItemPreview(command: string, item: string): void
}

/**
 * What the window records about a note by its file name. The step stays open
 * while the vault changes, so this is re-read each time the step is drawn and
 * once more when the command is invoked.
 */
export interface NoteLookup {
  /** What it is called now, and nothing where the window names it nothing. */
  getTitle(path: string): string
  /** The identity of the tab holding it, and nothing where none holds it. */
  getTabAt(path: string): string | null
}

/** The open files of the stores. A store settles a changed file itself, so it asks the person nothing. */
export type StoredNotes = Omit<Notes, 'isAsking'>

/**
 * One store of open files, as accessed by commands. Each note-type editor
 * keeps one.
 */
export interface Store {
  /** Whether this store holds a file open under that identity. */
  has(id: string): boolean
  getPath(id: string): string
  /** What it is called, under the identity it opened under. */
  getTitle(id: string): string
  /** Answers once nothing of it is on its way to the file. */
  flushPending(id: string): Promise<void>
  /** The tab holding it releases it. */
  close(id: string): void
  /** The identity of the tab standing at a file, and nothing where none does. */
  getTabAt(path: string): string | null
}
