import { describe, expect, it } from 'vitest'
import { listContributionSections } from './contributions'
import type { PluginSettingInfo } from './pluginInfo'
import { createMockPluginInfo } from './testing/listing'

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
        { kind: 'slots', items: [{ text: 'statusBar', detail: 'statusBar', keys: '' }] },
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
      { kind: 'slots', rows: [{ text: 'statusBar', note: '', code: '', keys: '' }] },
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
