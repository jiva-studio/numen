import {
  APP_COMMAND_OWNER,
  getCommandOwner,
  getKeybindingId,
  type Keybinding,
  type UserKeybinding,
} from '@numen/plugin-host'
import type { Command } from '@/entities/command'
import { COMMAND, SETTING_COMMAND_PREFIX } from '@/shared/model/command'

/** One command and the conditions and arguments of its shortcut. */
export interface ShortcutEntry {
  readonly id: string
  readonly title: string
  readonly owner: string
  readonly source: UserKeybinding
  readonly defaults: readonly string[]
  readonly command?: Command
}

export interface ShortcutCatalog {
  readonly commands: readonly Command[]
  readonly defaults: readonly Keybinding[]
  readonly getOwner: (id: string) => string
  readonly isEnabled: (id: string) => boolean
  readonly paletteTitle: string
}

function getSource(command: Command): UserKeybinding {
  return {
    owner: getCommandOwner(command.id),
    command: command.id,
    key: '',
    ...(command.when ? { when: command.when } : {}),
  }
}

function getDefaultSource(binding: Keybinding): UserKeybinding {
  return {
    owner: binding.owner,
    command: binding.command,
    key: binding.key,
    ...(binding.when ? { when: binding.when } : {}),
    ...(Object.keys(binding.values).length ? { values: binding.values } : {}),
  }
}

function findCommand(binding: Keybinding, commands: readonly Command[]): Command | undefined {
  return commands.find((command) => {
    if (command.id === binding.command && !Object.keys(binding.values).length) return true
    if (command.command !== binding.command || !command.values) return false
    return getKeybindingId({ ...binding, values: command.values }) === getKeybindingId(binding)
  })
}

function isEnabled(catalog: ShortcutCatalog, owner: string): boolean {
  return owner === APP_COMMAND_OWNER || catalog.isEnabled(owner)
}

function createDefaultEntry(
  catalog: ShortcutCatalog,
  binding: Keybinding,
  command: Command | undefined,
  entries: ReadonlyMap<string, ShortcutEntry>,
): ShortcutEntry {
  const source = getDefaultSource(binding)
  const id = getKeybindingId(source)
  const defaults = [...(entries.get(id)?.defaults ?? []), binding.key]
  return {
    id,
    source,
    defaults,
    title: command?.text ?? catalog.paletteTitle,
    owner: catalog.getOwner(binding.owner),
    ...(command ? { command } : {}),
  }
}

function listDefaultEntries(catalog: ShortcutCatalog) {
  const entries = new Map<string, ShortcutEntry>()
  const covered = new Set<string>()
  for (const binding of catalog.defaults) {
    if (!isEnabled(catalog, binding.owner) || !isEnabled(catalog, getCommandOwner(binding.command)))
      continue
    const command = findCommand(binding, catalog.commands)
    if (!command && binding.command !== COMMAND.openCommands) continue
    if (command) covered.add(command.id)
    const entry = createDefaultEntry(catalog, binding, command, entries)
    entries.set(entry.id, entry)
  }
  return { entries, covered }
}

/** The command list includes commands with no shortcut and keeps distinct conditional runs. */
export function listShortcutEntries(catalog: ShortcutCatalog): readonly ShortcutEntry[] {
  const { entries, covered } = listDefaultEntries(catalog)
  for (const command of catalog.commands) {
    if (covered.has(command.id) || command.id.startsWith(SETTING_COMMAND_PREFIX)) continue
    const source = getSource(command)
    if (!isEnabled(catalog, source.owner)) continue
    const id = getKeybindingId(source)
    entries.set(id, {
      id,
      source,
      defaults: [],
      title: command.text,
      owner: catalog.getOwner(source.owner),
      command,
    })
  }
  return [...entries.values()].sort(
    (a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id),
  )
}
