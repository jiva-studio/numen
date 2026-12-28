/**
 * The palette offers the commands of Numen Sync by the flags the plugin sets on the vault in front, read from its
 * real manifest, and named in English by its real texts.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { useDeclaredCommands } from '@/features/plugin-commands'
import { createVaultFlags, createWindowFacts } from '@/features/plugin-host'
import { createTestTransports } from '@/testing/coreAnswers'
import { createTestWindowBase } from '@/testing/windowBase'
import { createWindowTransport } from '@/testing/window'
import { createPluginDeclarations } from './createPluginDeclarations'
import { createWindowApi } from './createWindowApi'

const PLUGIN = 'md.numen.sync'

interface SyncManifest {
  readonly contributes: {
    readonly commands: readonly {
      readonly id: string
      readonly title: string
      readonly when?: string
    }[]
  }
}

const readPluginFile = (file: string): unknown =>
  JSON.parse(
    readFileSync(
      resolve(import.meta.dirname, '../../../../../../../plugins/numen-sync', file),
      'utf8',
    ),
  )

const manifest = readPluginFile('manifest.json') as SyncManifest
const english = readPluginFile('locales/en.json') as Readonly<Record<string, string>>

async function setup() {
  const api = createWindowApi(createTestTransports(createWindowTransport()))
  const base = createTestWindowBase(api)
  const listDeclaredCommands = async () => ({
    commands: manifest.contributes.commands.map((one) => ({
      pluginId: PLUGIN,
      ...one,
      title: english[one.title] ?? one.title,
      arguments: [],
    })),
    slots: [],
    handlers: [],
    keybindings: [],
  })
  const vaultFlags = createVaultFlags()
  const declarations = createPluginDeclarations({
    api: { ...api.plugins.declaredCommands, listDeclaredCommands },
    rest: base.foundation.rest,
    log: base.foundation.log,
    vaultFlags,
    facts: createWindowFacts({
      appCommands: base.appCommands,
      getTarget: base.getTarget,
      isPaletteOpen: () => false,
      getVaultFlags: vaultFlags.getFlags,
    }),
    itemLists: base.itemLists,
    tabOpeners: { openFile: async () => undefined },
  })
  await declarations.declared.load()
  const commands = useDeclaredCommands({
    state: declarations.declared,
    list: listDeclaredCommands,
    run: async () => ({ ok: true as const, value: { message: '', openedPath: '' }, params: {} }),
    listItems: async () => [],
  })
  const target = { ...base.getTarget(), vault: { id: 'sea', name: 'Sea' }, isReady: true }
  const host = declarations.hostParts[1]?.window?.getVaultFlags?.(PLUGIN)
  const offers = (title: string): boolean =>
    commands.paletteCommands.value.some(
      (one) => one.text === title && one.isAvailable(target, {} as never),
    )
  return { host, offers }
}

describe('the palette over a vault in front, with the commands of Numen Sync', () => {
  it('offers Sync this vault once the plugin reports an identity for the vault', async () => {
    const { host, offers } = await setup()
    expect(offers('Sync this vault')).toBe(false)

    host?.setFlag('sea', 'hasIdentity', true)
    host?.setFlag('sea', 'isSynced', false)

    expect(offers('Sync this vault')).toBe(true)
  })

  it('offers nothing of Sync for a vault the plugin reports no identity for', async () => {
    const { host, offers } = await setup()

    host?.setFlag('sea', 'hasIdentity', false)
    host?.setFlag('sea', 'isSynced', false)

    expect(offers('Sync this vault')).toBe(false)
    expect(offers('Get a vault from the cloud...')).toBe(false)
  })
})
