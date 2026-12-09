/**
 * The manifest of the sync plugin declares what the notes sync needs: the permissions to read and write
 * the vault, the service of the backend, the event that wakes it and the setting of its interval.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

interface Setting {
  readonly key: string
  readonly type: string
  readonly default?: unknown
  readonly min?: number
  readonly description?: string
}

interface Manifest {
  readonly permissions: readonly string[]
  readonly services?: readonly string[]
  readonly activationEvents?: readonly { readonly event: string; readonly when?: string }[]
  readonly settings: readonly Setting[]
  readonly settingsViews?: readonly {
    readonly id: string
    readonly title: string
    readonly page?: string
    readonly tab?: string
  }[]
  readonly settingsTabs?: readonly { readonly id: string; readonly title: string }[]
  readonly contributes?: Record<string, unknown>
}

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as Manifest

const sharing = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../sharing.json'), 'utf8'),
) as Partial<Manifest>

describe('the manifest of the sync plugin', () => {
  it('asks to read and write the vault besides the identity', () => {
    expect(manifest.permissions).toStrictEqual(
      expect.arrayContaining(['identity', 'identity:link', 'vault:read', 'vault:write']),
    )
  })

  it('serves its own service and wakes on a change of any file', () => {
    expect(manifest.services).toStrictEqual(['md.numen.tools.sync'])
    expect(manifest.activationEvents).toStrictEqual([{ event: 'onFilesChanged' }])
  })

  it('has a setting of the seconds between checks while the server is not heard', () => {
    const interval = manifest.settings.find((one) => one.key === 'syncIntervalSeconds')

    expect(interval).toMatchObject({
      type: 'number',
      default: 60,
      min: 60,
      description: 'Seconds between checks while the server is not heard',
    })
  })

  it('has a setting of how long a removed file is watched before the removal is sent', () => {
    const delay = manifest.settings.find((one) => one.key === 'removalDelaySeconds')

    expect(delay).toMatchObject({
      type: 'number',
      default: 60,
      min: 1,
      description: 'How long a removed file is watched before the removal is sent',
    })
  })

  it('keeps the setting of the server', () => {
    expect(manifest.settings.map((one) => one.key)).toContain('server')
  })

  it('declares the tab Sync that holds the view of the vaults', () => {
    expect(manifest.settingsTabs).toStrictEqual([{ id: 'sync', title: 'Sync' }])
  })

  it('declares the view of the synced vaults and the subscription view of the page of the identity', () => {
    expect(manifest.settingsViews).toStrictEqual([
      { id: 'vaults', title: 'Synced vaults', tab: 'sync' },
      { id: 'subscription', title: 'Subscription', page: 'identity' },
    ])
  })

  it('offers "Sync this vault" and "Stop syncing this vault" on the root of the file tree', () => {
    const contributes = manifest.contributes as {
      slots: readonly Record<string, string>[]
      commands: readonly Record<string, string>[]
    }

    expect(contributes.commands).toContainEqual(
      expect.objectContaining({ id: 'vault.sync', title: 'Sync this vault' }),
    )
    expect(contributes.slots).toContainEqual(
      expect.objectContaining({
        slot: 'fileTree.context',
        command: 'vault.sync',
        when: 'target.isRoot && vault.flags.md.numen.tools.sync.hasIdentity == true && vault.flags.md.numen.tools.sync.isSynced == false',
      }),
    )
    expect(contributes.commands).toContainEqual(
      expect.objectContaining({ id: 'vault.stopSync', title: 'Stop syncing this vault' }),
    )
    expect(contributes.slots).toContainEqual(
      expect.objectContaining({
        slot: 'fileTree.context',
        command: 'vault.stopSync',
        when: 'target.isRoot && vault.flags.md.numen.tools.sync.isSynced == true',
      }),
    )
    expect(contributes).not.toHaveProperty('tabKinds')
  })

  it('declares no entry of folder sharing, which only a build with sharing adds', () => {
    const contributes = manifest.contributes as {
      slots: readonly Record<string, string>[]
      commands: readonly Record<string, string>[]
    }

    expect(contributes.commands.map((one) => one.id)).not.toContain('share.open')
    expect(contributes.commands.map((one) => one.id)).not.toContain('share.accept')
    expect(contributes.slots.map((one) => one.command)).not.toContain('share.open')
    expect(manifest.settings.map((one) => one.key)).not.toContain('receivedFolder')
    expect(manifest.settingsViews?.map((one) => one.id)).not.toContain('shares')
  })

  it('declares in sharing.json "Share..." on a folder, the command that accepts a shared folder, its setting and its view', () => {
    const contributes = sharing.contributes as {
      slots: readonly Record<string, string>[]
      commands: readonly Record<string, string>[]
    }

    expect(contributes.commands).toContainEqual(
      expect.objectContaining({ id: 'share.open', title: 'Share...' }),
    )
    expect(contributes.slots).toContainEqual(
      expect.objectContaining({
        slot: 'fileTree.context',
        command: 'share.open',
        when: 'target.isFolder && vault.flags.md.numen.tools.sync.isSynced == true',
      }),
    )
    expect(contributes.commands).toContainEqual(
      expect.objectContaining({ id: 'share.accept', title: 'Accept a shared folder...' }),
    )
    expect(sharing.settings?.find((one) => one.key === 'receivedFolder')).toMatchObject({
      type: 'string',
      default: '',
    })
    expect(sharing.settingsViews).toStrictEqual([
      { id: 'shares', title: 'Shared folders', tab: 'sync' },
    ])
  })

  it('asks to open links of the system browser', () => {
    expect(manifest.permissions).toContain('link:open')
  })

  it('declares no license of its own', () => {
    expect(manifest.contributes).not.toHaveProperty('licenses')
  })
})

describe('the entries of Numen Sync while the device has no identity', () => {
  const hasIdentityOnly = 'vault.flags.md.numen.tools.sync.hasIdentity == true'

  it('are offered only where the hasIdentity flag of the vault is true', () => {
    const contributes = manifest.contributes as {
      commands: readonly Record<string, string>[]
    }
    const commands = contributes.commands.filter((one) =>
      ['vault.sync', 'vault.stopSync', 'vault.fromCloud'].includes(one.id ?? ''),
    )

    expect(commands.map((one) => one.when)).toStrictEqual([
      hasIdentityOnly,
      hasIdentityOnly,
      hasIdentityOnly,
    ])
  })

  it('include the commands of sharing', () => {
    const contributes = sharing.contributes as {
      commands: readonly Record<string, string>[]
    }

    expect(contributes.commands.map((one) => one.when)).toStrictEqual([
      hasIdentityOnly,
      hasIdentityOnly,
    ])
  })
})
