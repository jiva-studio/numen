/**
 * A setting of type list on the page of a plugin: each add, remove and reset written as the whole
 * list, and the card a request names. The installation holds a write as requested until the vault
 * answers, as the window does, so a second add is built on the first. Every value here is invented.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { mount } from '@vue/test-utils'
import PluginDetail from './PluginDetail.vue'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import type { MarkedSetting } from '@/features/plugin-settings'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import { getSettingAt as at } from '@/testing/settings/settingAt'
import type { PluginInfo, PluginSettingInfo, SettingEdit } from '@/entities/settings'
import type { JsonObject, JsonValue } from '@/shared/api/json'

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const PLUGIN_ID = 'org.example.tasks'

const FOLDERS: PluginSettingInfo = {
  key: 'ignoredFolders',
  type: 'list',
  title: 'Ignored folders',
  description: 'Folders whose notes are not searched for tasks',
  default: [],
}

const TASKS: PluginInfo = createPluginInfo(PLUGIN_ID, 'Tasks', { settings: [FOLDERS] })

const createListDetail = (
  file: JsonObject = {},
  plugin: PluginInfo = TASKS,
  markedSetting: MarkedSetting | null = null,
) => {
  const writes: SettingEdit[] = []
  const requested = new Map<string, JsonValue>()
  const installation = createInstallation({
    getSetting: (path) =>
      requested.has(path.join('/')) ? requested.get(path.join('/')) : at(file, path),
    isRequested: (path) => requested.has(path.join('/')),
    write: (edits) => {
      writes.push(...edits)
      for (const edit of edits)
        requested.set(edit.at.join('/'), JSON.parse(edit.value) as JsonValue)
    },
    plugins: ref([plugin]),
  })
  const wrapper = mount(PluginDetail, {
    props: {
      settings: installation.settings,
      manager: installation.plugin,
      connections: installation.connections,
      plugin,
      markedSetting,
    },
  })
  const getCard = () => wrapper.get('[data-testid="setting-list-ignoredFolders"]')
  const add = async (text: string) => {
    await getCard().get('button[aria-label="Add"]').trigger('click')
    const field = getCard().get('input')
    await field.setValue(text)
    await field.trigger('keydown', { key: 'Enter' })
  }
  const remove = (item: string) =>
    getCard().get(`button[aria-label="Remove ${item}"]`).trigger('click')
  const readWrites = () =>
    writes.map((one) => ({ at: one.at, value: JSON.parse(one.value) as JsonValue }))
  return { wrapper, getCard, add, remove, readWrites }
}

const findResets = (wrapper: ReturnType<typeof createListDetail>['wrapper']) =>
  wrapper.findAll('button').filter((one) => one.attributes('aria-label')?.startsWith('Reset'))

describe('a list setting on the page of a plugin', () => {
  it('draws the list apart from the rows of the plugin', () => {
    const { wrapper } = createListDetail()

    expect(wrapper.findAllComponents(SettingRow).map((one) => one.props('name'))).toStrictEqual([])
  })

  it('writes an item committed by Enter as the last item of the list', async () => {
    const { add, readWrites } = createListDetail({
      [PLUGIN_ID]: { ignoredFolders: ['templates', 'archive/old'] },
    })

    await add('  drafts ')

    expect(readWrites()).toStrictEqual([
      { at: [PLUGIN_ID, 'ignoredFolders'], value: ['templates', 'archive/old', 'drafts'] },
    ])
  })

  it('writes the list without the item removed and keeps the others', async () => {
    const { remove, readWrites } = createListDetail({
      [PLUGIN_ID]: { ignoredFolders: ['templates', 'archive/old', 'drafts'] },
    })

    await remove('archive/old')

    expect(readWrites()).toStrictEqual([
      { at: [PLUGIN_ID, 'ignoredFolders'], value: ['templates', 'drafts'] },
    ])
  })

  it('writes both items when two items are added one after the other', async () => {
    const { add, readWrites } = createListDetail({
      [PLUGIN_ID]: { ignoredFolders: ['templates'] },
    })

    await add('drafts')
    await add('archive/old')

    expect(readWrites().at(-1)).toStrictEqual({
      at: [PLUGIN_ID, 'ignoredFolders'],
      value: ['templates', 'drafts', 'archive/old'],
    })
  })

  it('offers reset for a list changed from its default, and reset writes the default', async () => {
    const plugin = createPluginInfo(PLUGIN_ID, 'Tasks', {
      settings: [{ ...FOLDERS, default: ['templates'] }],
    })
    const { wrapper, readWrites } = createListDetail(
      { [PLUGIN_ID]: { ignoredFolders: ['templates', 'drafts'] } },
      plugin,
    )

    const resets = findResets(wrapper)
    expect(resets.map((one) => one.attributes('aria-label'))).toStrictEqual([
      'Reset Ignored folders to its default',
    ])
    await resets[0]!.trigger('click')

    expect(readWrites()).toStrictEqual([
      { at: [PLUGIN_ID, 'ignoredFolders'], value: ['templates'] },
    ])
  })

  it('offers no reset while the list holds its default', () => {
    const plugin = createPluginInfo(PLUGIN_ID, 'Tasks', {
      settings: [{ ...FOLDERS, default: ['templates'] }],
    })
    const { wrapper } = createListDetail({ [PLUGIN_ID]: { ignoredFolders: ['templates'] } }, plugin)

    expect(findResets(wrapper)).toHaveLength(0)
  })

  it('draws a list setting that is marked by a health item with the mark in its header', () => {
    const { getCard } = createListDetail({}, TASKS, { pluginId: PLUGIN_ID, setting: FOLDERS.key })

    expect(getCard().attributes('data-marked')).toBeDefined()
  })

  it('scrolls the card of the list a request names into view', () => {
    const scrolled: Element[] = []
    Element.prototype.scrollIntoView = function (this: Element) {
      scrolled.push(this)
    }

    try {
      const { getCard } = createListDetail({}, TASKS, { pluginId: PLUGIN_ID, setting: FOLDERS.key })

      expect(scrolled).toContain(getCard().element)
    } finally {
      delete (Element.prototype as { scrollIntoView?: unknown }).scrollIntoView
    }
  })
})
