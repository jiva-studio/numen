import { describe, expect, it } from 'vitest'
import { listContributionSections } from './contributions'
import type { PluginSettingInfo } from './pluginInfo'
import { createMockPluginInfo } from './testing/listing'
import { createMockReport } from './testing/report'

const setting = (key: string, title: string, description: string): PluginSettingInfo => ({
  key,
  type: 'string',
  title,
  description,
  default: '',
})

describe('listContributionSections', () => {
  it('lists the permissions, then the settings, then the rest of the manifest', () => {
    const info = createMockPluginInfo('sample.sync', 'Sync', {
      settings: [setting('server', 'Server', 'The address of the sync server.')],
      contributions: [
        { kind: 'commands', items: [{ text: 'Sync now', detail: 'sync.now', keys: 'mod+s' }] },
        { kind: 'slots', items: [{ text: 'titleBar.status', detail: 'Sync status', keys: '' }] },
        { kind: 'permissions', items: [{ text: 'vault:read', detail: '', keys: '' }] },
      ],
    })

    expect(listContributionSections(info)).toStrictEqual([
      {
        kind: 'permissions',
        rows: [
          { text: 'Read your notes, files and tabs.', note: '', code: 'vault:read', keys: '' },
        ],
      },
      {
        kind: 'settings',
        rows: [{ text: 'Server', note: 'The address of the sync server.', code: '', keys: '' }],
      },
      {
        kind: 'commands',
        rows: [{ text: 'Sync now', note: '', code: 'sync.now', keys: 'mod+s' }],
      },
      { kind: 'slots', rows: [{ text: 'Title bar', note: 'Sync status', code: '', keys: '' }] },
    ])
  })

  it('lists one row per slot: its place and the titles of what is placed there', () => {
    const info = createMockPluginInfo('sample.sync', 'Sync', {
      contributions: [
        {
          kind: 'slots',
          items: [
            { text: 'fileTree.context', detail: 'Sync this vault', keys: '' },
            { text: 'sample.panel', detail: '', keys: '' },
            { text: 'fileTree.context', detail: 'Stop syncing this vault', keys: '' },
          ],
        },
      ],
    })

    expect(
      listContributionSections(info, { 'fileTree.context': 'File Tree › Row menu' }),
    ).toStrictEqual([
      {
        kind: 'slots',
        rows: [
          {
            text: 'File Tree › Row menu',
            note: 'Sync this vault, Stop syncing this vault',
            code: '',
            keys: '',
          },
          { text: 'sample.panel', note: '', code: '', keys: '' },
        ],
      },
    ])
  })

  it('names a setting without a title by its key', () => {
    const info = createMockPluginInfo('sample.sync', 'Sync', {
      settings: [setting('server', '', '')],
    })

    expect(listContributionSections(info)).toStrictEqual([
      { kind: 'settings', rows: [{ text: 'server', note: '', code: '', keys: '' }] },
    ])
  })

  it('lists nothing for a plugin that declares nothing, or of which the host knows nothing', () => {
    expect(listContributionSections(createMockPluginInfo('sample.empty', 'Empty'))).toStrictEqual(
      [],
    )
    expect(listContributionSections(undefined)).toStrictEqual([])
  })
})

describe('the downloads and the release artifacts of the Contributes tab', () => {
  it('come last, a download with its size on each platform and an artifact with its size, hash and link', () => {
    const info = createMockPluginInfo('sample.sync', 'Sync', {
      contributions: [
        { kind: 'permissions', items: [{ text: 'vault:read', detail: '', keys: '' }] },
      ],
    })
    const report = createMockReport({
      downloads: [
        {
          id: 'onnxruntime',
          kind: 'runtime',
          version: '1.23.0',
          platforms: [
            { platform: 'linux/amd64', size: 8257032, sha256: 'b6deea7f' },
            { platform: 'darwin/arm64', size: null, sha256: '8182db0e' },
            { platform: 'windows', size: 950, sha256: '0c1d2e3f' },
          ],
        },
      ],
      artifacts: [
        {
          name: 'sync-linux-amd64.zip',
          platform: 'linux',
          arch: 'amd64',
          size: 10485760,
          sha256: 'a1b2c3d4',
          url: 'https://dl.example.org/sync-linux-amd64.zip',
        },
      ],
    })

    expect(listContributionSections(info, {}, report).slice(-2)).toStrictEqual([
      {
        kind: 'downloads',
        rows: [
          {
            text: 'onnxruntime 1.23.0',
            note: 'Linux amd64 8.3 MB, macOS arm64 size unknown, Windows 950 B',
            code: '',
            keys: '',
          },
        ],
      },
      {
        kind: 'artifacts',
        rows: [
          {
            text: 'sync-linux-amd64.zip',
            note: '10 MB',
            code: 'a1b2c3d4',
            keys: '',
            href: 'https://dl.example.org/sync-linux-amd64.zip',
          },
        ],
      },
    ])
  })

  it('are left out where the registry lists none, and shown for a plugin without a manifest', () => {
    const report = createMockReport({ downloads: [], artifacts: [] })

    expect(listContributionSections(undefined, {}, report)).toStrictEqual([])
    expect(
      listContributionSections(undefined, {}, createMockReport()).map((one) => one.kind),
    ).toStrictEqual(['downloads', 'artifacts'])
  })
})
