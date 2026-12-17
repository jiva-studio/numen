/**
 * The menu over the root of the vault, built from the real manifest of Numen Sync, offers nothing of Sync while the
 * plugin reports no identity on the device, and the entry that fits the vault once it does.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it, vi } from 'vitest'
import { computed } from 'vue'
import { createSlotRegistry, createWhenReader } from '@numen/plugin-host'
import type { CommandTarget } from '@/shared/model/command'
import { createVaultFlags } from './createVaultFlags'
import { createWindowFacts } from './createWindowFacts'
import { createWindowSlots } from './createWindowSlots'

const PLUGIN = 'md.numen.tools.sync'
const ROOT = { path: '', title: '', isFolder: true, others: [], tab: '' }

interface SyncManifest {
  readonly contributes: {
    readonly commands: readonly { readonly id: string; readonly title: string }[]
    readonly slots: readonly {
      readonly slot: string
      readonly command?: string
      readonly when?: string
    }[]
  }
}

const manifest = JSON.parse(
  readFileSync(
    resolve(import.meta.dirname, '../../../../../../../../../plugins/tools-sync/manifest.json'),
    'utf8',
  ),
) as SyncManifest

function setup() {
  const flags = createVaultFlags()
  const slots = createWindowSlots({
    declaredCommands: {
      slots: computed(() =>
        manifest.contributes.slots.flatMap((one) =>
          one.command === undefined
            ? []
            : [
                {
                  pluginId: PLUGIN,
                  slot: one.slot,
                  command: one.command,
                  ...(one.when ? { when: one.when } : {}),
                },
              ],
        ),
      ),
      commands: computed(() =>
        manifest.contributes.commands.map((one) => ({ pluginId: PLUGIN, ...one, arguments: [] })),
      ),
      contributions: {
        slotPoints: computed(() => [
          { pluginId: 'md.numen.views.tree', slot: 'fileTree.context', title: 'Row menu' },
        ]),
        handlers: computed(() => []),
      },
      whenContext: {
        getContentTypes: () => ({}),
        getConfig: () => ({}),
        whenReader: createWhenReader(),
      },
    },
    facts: createWindowFacts({
      appCommands: [],
      getTarget: () => ({ tab: '', vault: { id: 'sea' }, isReady: true }) as CommandTarget,
      isPaletteOpen: () => false,
      getVaultFlags: flags.getFlags,
    }),
    writeIssue: vi.fn(),
  })
  const registry = createSlotRegistry({
    getEntries: () => slots.hostDeps.slots.getSlotEntries(new Map()),
    findCommand: slots.hostDeps.slots.createSlotCommandFinder({
      getPluginCommands: () => [],
      hasPluginItems: () => false,
    }),
    findView: () => undefined,
    when: {
      getValues: slots.hostDeps.slots.getSlotWhenValues,
      reader: slots.hostDeps.commands.whenReader,
    },
  })
  const list = () =>
    registry
      .getEntries('fileTree.context', ROOT)
      .flatMap((one) => (one.kind === 'command' ? [one.command] : []))
  return { host: flags.createHost(PLUGIN), list }
}

describe('the menu over the root of the vault, with the entries of Numen Sync', () => {
  it('offers no entry of Sync where the plugin has no identity to report', () => {
    const { host, list } = setup()

    host.setFlag('sea', 'hasIdentity', false)
    host.setFlag('sea', 'isSynced', false)

    expect(list()).toStrictEqual([])
  })

  it('offers to sync the vault once the device has an identity', () => {
    const { host, list } = setup()

    host.setFlag('sea', 'hasIdentity', true)
    host.setFlag('sea', 'isSynced', false)

    expect(list()).toStrictEqual([`${PLUGIN}:vault.sync`])
  })

  it('offers to stop syncing a synced vault, and offers nothing again once the identity is deleted', () => {
    const { host, list } = setup()
    host.setFlag('sea', 'hasIdentity', true)
    host.setFlag('sea', 'isSynced', true)
    expect(list()).toStrictEqual([`${PLUGIN}:vault.stopSync`])

    host.setFlag('sea', 'hasIdentity', false)
    host.setFlag('sea', 'isSynced', false)

    expect(list()).toStrictEqual([])
  })
})
