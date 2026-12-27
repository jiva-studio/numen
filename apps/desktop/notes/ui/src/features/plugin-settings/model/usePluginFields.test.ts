import { describe, expect, it, vi } from 'vitest'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import type { PluginSettingInfo } from '@/entities/settings'
import type { JsonValue } from '@/shared/api/json'
import { getPluginLists } from './usePluginFields'

const FOLDERS: PluginSettingInfo = {
  key: 'ignoredFolders',
  type: 'list',
  title: 'Ignored folders',
  description: '',
  default: ['templates'],
}

const createLists = (stored?: JsonValue) => {
  const plugin = createPluginInfo('org.example.tasks', 'Tasks', { settings: [FOLDERS] })
  let value = stored
  const { settings, plugin: host } = createInstallation({ getSetting: () => value })
  const setSetting = vi.fn((_key: string, next: JsonValue) => {
    value = next
  })
  const lists = getPluginLists(
    { getSettings: () => settings, getHost: () => host, getPlugin: () => plugin },
    { setSetting },
  )
  return { lists, setSetting, getItems: () => lists.getListSetting(FOLDERS.key, FOLDERS.default) }
}

describe('the items of a list setting', () => {
  it('are the default while no list is stored', () => {
    expect(createLists().getItems()).toStrictEqual(['templates'])
  })

  it('are only the strings of a stored list', () => {
    expect(createLists(['archive', 3, null]).getItems()).toStrictEqual(['archive'])
  })

  it('are none for a stored value that is no list', () => {
    expect(createLists('templates,archive').getItems()).toStrictEqual([])
  })

  it('are written without the removed one on top of an item added before', () => {
    const { lists, setSetting } = createLists(['archive'])

    lists.addItem(FOLDERS, 'drafts')
    lists.removeItem(FOLDERS, 'archive')

    expect(setSetting.mock.calls).toStrictEqual([
      ['ignoredFolders', ['archive', 'drafts']],
      ['ignoredFolders', ['drafts']],
    ])
  })
})
