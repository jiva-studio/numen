/** Which commands a plugin runs and which permission each of them needs. Every plugin here is invented. */
import { describe, expect, it } from 'vitest'
import type { CommandsHost } from '@numen/plugin-sdk'
import { createMockCommandsHost } from '@numen/plugin-sdk/testing'
import { createTestContextHost } from '../../testing/contextHost'
import { createPluginParts } from '../context'

const TARGET = { path: 'a.md', title: 'A', isFolder: false, others: [], tab: '' }

const LISTED_COMMANDS = [
  'app:note.trash',
  'app:note.createChild',
  'app:note.rename',
  'md.numen.engines.transcription:transcript.create',
]

const COMMAND_PERMISSIONS: Readonly<Record<string, string>> = {
  'md.numen.other:vault.archive': 'vault:manage',
}

const setUp = (permissions: readonly string[]) => {
  const commands = createMockCommandsHost()
  const host = createTestContextHost({
    window: { getCommands: () => commands },
    ui: {
      commandAccess: {
        isListed: (command) => LISTED_COMMANDS.includes(command) || command in COMMAND_PERMISSIONS,
        getPermission: (command) => COMMAND_PERMISSIONS[command],
      },
    },
  })
  const { ui } = createPluginParts('md.numen.sample', host, {
    id: 'md.numen.sample',
    name: 'Sample',
    version: '1.0.0',
    permissions,
  }).host
  const run: CommandsHost['run'] = (...args) => ui.commands!.run(...args)
  return { run, commands }
}

describe('a command a plugin runs', () => {
  it.each(LISTED_COMMANDS)('runs %s, which a slot lists, with vault:write', async (id) => {
    const { run, commands } = setUp(['vault:write'])

    await run(id, TARGET)

    expect(commands.getRuns()).toStrictEqual([{ command: id, target: TARGET, itemId: undefined }])
  })

  it.each([
    'md.numen.sample:deck.create',
    'app:vault.create',
    'app:settings.open',
    'app:note.create',
  ])('runs %s, its own or one of the application, that no slot lists', async (id) => {
    const { run, commands } = setUp(['vault:write'])

    await run(id)

    expect(commands.getRuns()).toHaveLength(1)
  })

  it.each([
    'app:vault.delete',
    'md.numen.other:deck.remove',
    'md.numen.sample.evil:deck.remove',
    'x:md.numen.sample:deck.remove',
    'deck.remove',
    'md.numen.sample',
  ])('rejects %s, a command it does not own that no slot lists', async (id) => {
    const { run, commands } = setUp(['vault:write'])

    await expect(run(id, TARGET)).rejects.toThrowError(/does not own and no slot lists/)
    expect(commands.getRuns()).toStrictEqual([])
  })
})

describe('the permission a command needs', () => {
  it('is vault:read to show a note in the plex', async () => {
    const { run, commands } = setUp(['vault:read'])

    await run('app:file.reveal', TARGET)

    expect(commands.getRuns()).toHaveLength(1)
  })

  it.each(['app:vault.create', 'app:note.rename'])(
    'is vault:write to run %s, which changes the vault',
    async (id) => {
      const { run, commands } = setUp(['vault:read'])

      await expect(run(id, TARGET)).rejects.toThrowError(
        'lacks required permission "vault:write" for commands.run',
      )
      expect(commands.getRuns()).toStrictEqual([])
    },
  )

  it('is one of the vault, so a plugin with none runs not even a command that shows a note', async () => {
    const { run, commands } = setUp([])

    await expect(run('app:file.reveal', TARGET)).rejects.toThrowError('lacks required permission')
    expect(commands.getRuns()).toStrictEqual([])
  })

  it('is also the one the command declares', async () => {
    const id = 'md.numen.other:vault.archive'
    const writer = setUp(['vault:write'])
    await expect(writer.run(id, TARGET)).rejects.toThrowError(
      'lacks required permission "vault:manage" for commands.run',
    )
    expect(writer.commands.getRuns()).toStrictEqual([])

    const manager = setUp(['vault:write', 'vault:manage'])
    await manager.run(id, TARGET)
    expect(manager.commands.getRuns()).toStrictEqual([
      { command: id, target: TARGET, itemId: undefined },
    ])
  })
})

describe('the values of app:settings.open', () => {
  it('open the page "Identity and licenses" with vault:read', async () => {
    const { run, commands } = setUp(['vault:read'])

    await run('app:settings.open', undefined, undefined, { page: 'identity' })

    expect(commands.getRuns()).toStrictEqual([
      {
        command: 'app:settings.open',
        target: undefined,
        itemId: undefined,
        values: { page: 'identity' },
      },
    ])
  })

  it.each([
    [{ page: 'system' }, 'page'],
    [{ plugin: 'md.numen.sample', section: 'identity' }, 'section'],
  ])('are rejected as %o, as the command does not take a value of %s', async (values, name) => {
    const { run, commands } = setUp(['vault:write'])

    await expect(run('app:settings.open', undefined, undefined, values)).rejects.toThrowError(
      `with a value of "${name}" that the command does not take`,
    )
    expect(commands.getRuns()).toStrictEqual([])
  })
})
