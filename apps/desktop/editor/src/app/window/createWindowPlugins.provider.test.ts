/**
 * The cached file provider of the window: dropped when a vault-wide change fires,
 * and kept when only named paths change.
 */
import { describe, expect, it } from 'vitest'
import { createWindowTransport, getWindowParts, mountWindow, settle } from '@/testing/window'
import { APP_COMMAND_OWNER } from '@numen/plugin-loader'

const SYNC_PROVIDER = 'md.numen.tools.sync'

const absentEntry = {
  path: 'Lecture.mp4',
  name: 'Lecture.mp4',
  isFolder: false,
  isNote: false,
  type: '',
  isAbsent: true,
  provider: SYNC_PROVIDER,
}

const localEntry = {
  path: 'Notes.md',
  name: 'Notes.md',
  isFolder: false,
  isNote: true,
  type: '',
}

describe('the cached file provider of the window', () => {
  it('clears on a vault-wide change emitted by a plugin so a re-listing attaches no provider', async () => {
    let entries: (typeof absentEntry | typeof localEntry)[] = [absentEntry, localEntry]
    const window = await mountWindow(
      createWindowTransport({
        files: {
          listFiles: () => ({ entries }),
        },
      }),
    )
    const { pluginHost } = getWindowParts(window)
    const files = pluginHost.contextHost.vault.getFiles()

    const before = await files?.list('')
    expect(before?.find((one) => one.path === localEntry.path)?.provider).toBe(SYNC_PROVIDER)

    entries = [localEntry]
    let relistedProvider: string | undefined = 'not-listed'
    pluginHost.contextHost.events.onVaultChange('md.numen.views.file-tree', async () => {
      const after = await files?.list('')
      relistedProvider = after?.find((one) => one.path === localEntry.path)?.provider
    })

    pluginHost.contextHost.events.emitVaultChange(SYNC_PROVIDER, {})
    await settle()

    expect(relistedProvider).toBeUndefined()
  })

  it('keeps the cached provider when a path-scoped vault change fires', async () => {
    let entries: (typeof absentEntry | typeof localEntry)[] = [absentEntry, localEntry]
    const window = await mountWindow(
      createWindowTransport({
        files: {
          listFiles: () => ({ entries }),
        },
      }),
    )
    const { pluginHost } = getWindowParts(window)
    const files = pluginHost.contextHost.vault.getFiles()

    await files?.list('')
    entries = [localEntry]

    pluginHost.contextHost.events.emitVaultChange(APP_COMMAND_OWNER, { paths: [absentEntry.path] })
    await settle()

    const after = await files?.list('')
    expect(after?.find((one) => one.path === localEntry.path)?.provider).toBe(SYNC_PROVIDER)
  })
})
