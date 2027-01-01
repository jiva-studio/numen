import { describe, expect, it, vi } from 'vitest'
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
} from '@numen/plugin-host'
import { createSettingsStore } from '@/entities/settings'
import type { Command } from '@/entities/command'
import type { CommandTarget } from '@/shared/model/command'
import { createShortcutSettings } from './createShortcutSettings'

const owner = 'org.example.tree'
const command = (id: string, text: string): Command => ({
  id,
  text,
  group: 'window',
  isAvailable: () => true,
})

function create() {
  const host = createPluginHost({
    window: { ...NO_WINDOW, target: 'desktop.notes' },
    plugins: NO_PLUGINS,
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind: () => () => undefined },
    tabs: { ...NO_TABS, openTab: async () => 'tab-1' },
    slots: NO_SLOTS,
    vault: NO_VAULT,
    work: NO_WORK,
  })
  const settings = createSettingsStore(
    {
      getSettings: async () => ({ written: '{}', path: 'numen.json', version: 0n }),
      updateSettings: async ([edit]) => {
        expect(edit?.at).toEqual(['app', 'shortcuts', 'bindings'])
        return {
          written: JSON.stringify({
            app: { shortcuts: { bindings: JSON.parse(edit?.value ?? '[]') } },
          }),
          version: 1n,
        }
      },
    },
    vi.fn(),
  )
  const registry = host.keybindings.registry
  registry.register(owner, [
    { command: 'open', key: 'mod+shift+e', when: 'window.isVaultOpen' },
    { command: 'open', key: 'mod+shift+f', when: '!window.isVaultOpen' },
    {
      command: 'app:file.reveal',
      key: 'mod+alt+e',
      values: { kind: 'files' },
      when: 'target.isNote',
    },
    {
      command: 'app:file.reveal',
      key: 'mod+alt+g',
      values: { kind: 'graph' },
      when: 'target.isNote',
    },
  ])
  const shortcuts = createShortcutSettings({
    registry,
    settings,
    isMac: () => false,
    listCommands: () => [
      command('app:vault.search', 'Search'),
      command('app:note.rename', 'Rename'),
      command('org.example.tree:open', 'Open'),
      {
        ...command('app:file.reveal#kind=files', 'Files'),
        command: 'app:file.reveal',
        values: { kind: 'files' },
      },
      {
        ...command('app:file.reveal#kind=graph', 'Graph'),
        command: 'app:file.reveal',
        values: { kind: 'graph' },
      },
    ],
    getTarget: () => ({}) as CommandTarget,
    runs: { canRun: () => true, reportCannotRun: vi.fn() },
  })
  return { shortcuts, registry, settings }
}

describe('the shortcuts of the window', () => {
  it('changes only the selected run when two shortcuts pass different values', async () => {
    const { registry, shortcuts } = create()
    const files = shortcuts.rows.value.find((one) => one.title === 'Files')
    if (!files) throw new Error('missing command')
    await shortcuts.assign(files, 'mod+alt+b')
    expect(registry.getKeyFor('app:file.reveal', { kind: 'files' })).toBe('mod+alt+b')
    expect(registry.getKeyFor('app:file.reveal', { kind: 'graph' })).toBe('mod+alt+g')
    await shortcuts.reset(files)
    expect(registry.getKeyFor('app:file.reveal', { kind: 'files' })).toBe('mod+alt+e')
  })

  it('assigns a command without a default and restores the displaced shortcut on reset', async () => {
    const { registry, shortcuts } = create()
    const rename = shortcuts.rows.value.find((one) => one.title === 'Rename')
    if (!rename) throw new Error('missing command')
    expect(rename.keys).toEqual([])
    await shortcuts.assign(rename, 'ctrl+k')
    expect(registry.getKeyFor('app:note.rename')).toBe('ctrl+k')
    expect(registry.getKeyFor('app:vault.search')).toBeUndefined()
    await shortcuts.reset(rename)
    expect(registry.getKeyFor('app:note.rename')).toBeUndefined()
    expect(registry.getKeyFor('app:vault.search')).toBe('mod+k')
  })

  it('keeps the condition of the command through assignment and reset', async () => {
    const { registry, shortcuts } = create()
    const open = shortcuts.rows.value.find((one) => one.source.when === 'window.isVaultOpen')
    if (!open) throw new Error('missing command')
    const press = (code: string) =>
      new KeyboardEvent('keydown', { code, ctrlKey: true, shiftKey: true })
    await shortcuts.assign(open, 'mod+shift+f')
    expect(registry.match(press('KeyF'), { 'window.isVaultOpen': true })?.when).toBe(
      'window.isVaultOpen',
    )
    expect(registry.match(press('KeyF'), { 'window.isVaultOpen': false })?.when).toBe(
      '!window.isVaultOpen',
    )
    await shortcuts.reset(open)
    expect(registry.match(press('KeyE'), { 'window.isVaultOpen': true })?.command).toBe(
      'org.example.tree:open',
    )
    expect(registry.match(press('KeyF'), { 'window.isVaultOpen': false })?.command).toBe(
      'org.example.tree:open',
    )
  })

  it('ignores an unknown command and removes user choices of a disabled plugin', () => {
    const { registry, shortcuts, settings } = create()
    settings.state.target.value = {
      app: {
        shortcuts: {
          bindings: [
            { owner, command: 'org.example.tree:open', key: 'mod+y', when: 'window.isVaultOpen' },
            { owner: 'app', command: 'app:missing', key: 'mod+u' },
          ],
        },
      },
    }
    expect(registry.getKeyFor('app:missing')).toBeUndefined()
    expect(registry.getKeyFor('org.example.tree:open')).toBe('mod+y')
    settings.changes.emit([{ at: [owner, 'enabled'], value: 'false' }])
    registry.unregister(owner)
    expect(shortcuts.rows.value.find((one) => one.title === 'Open')).toBeUndefined()
    expect(registry.getKeyFor('org.example.tree:open')).toBeUndefined()
  })
})
