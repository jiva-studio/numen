import { ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { PluginInfo } from '@/entities/settings'
import {
  createCatalogEntry,
  createInstallation,
  createPluginInfo,
  createSettingsState,
} from '@/testing/settings/installation'
import { usePluginDetail, usePluginSwitch, useSlotPlaces } from './usePluginDetail'
import { usePluginsList } from './usePluginsList'
import { useSettingsTab } from './useSettingsTab'

describe('usePluginDetail and usePluginSwitch', () => {
  it('tracks pending state, platform, and drops stale reads and deletions across plugin switches', async () => {
    const p1 = createPluginInfo('p1', 'Plugin One')
    const p2 = createPluginInfo('p2', 'Plugin Two')
    const currentPlugin = ref<PluginInfo>(p1)
    const platform = ref('darwin')

    const dataResolvers = new Map<string, (count: number) => void>()
    const readmeResolvers = new Map<string, (text: string) => void>()
    const deleteResolvers = new Map<string, (problem: string) => void>()

    const installation = createInstallation({
      getPlatform: () => platform.value,
      isPending: (at) => at[0] === 'p1' && at[1] === 'enabled',
      getPluginData: vi.fn(
        (id: string) =>
          new Promise<number>((resolve) => {
            dataResolvers.set(id, resolve)
          }),
      ),
      getReadme: vi.fn(
        (id: string) =>
          new Promise<string>((resolve) => {
            readmeResolvers.set(id, resolve)
          }),
      ),
      deletePluginData: vi.fn(
        (id: string) =>
          new Promise<string>((resolve) => {
            deleteResolvers.set(id, resolve)
          }),
      ),
    })

    const deps = {
      getSettings: () => installation.settings,
      getManager: () => installation.plugin,
      getPlugin: () => currentPlugin.value,
    }

    const sw = usePluginSwitch(deps)
    expect(sw.isPending.value).toBe(true)

    const detail = usePluginDetail(deps)
    expect(detail.isApple.value).toBe(true)
    expect(detail.deleteProblem.value).toBe('')
    expect(detail.readmeText.value).toBe('')
    expect(detail.fileCount.value).toBe(0)

    platform.value = 'linux'
    expect(detail.isApple.value).toBe(false)

    // Switch to p2 while p1 initial reads are still in flight
    const p1DataResolve = dataResolvers.get('p1')
    const p1ReadmeResolve = readmeResolvers.get('p1')
    currentPlugin.value = p2
    await flushPromises()

    // Resolve p2 first, then stale p1
    dataResolvers.get('p2')?.(4)
    readmeResolvers.get('p2')?.('Readme Two')
    await flushPromises()
    expect(detail.fileCount.value).toBe(4)
    expect(detail.readmeText.value).toBe('Readme Two')

    p1DataResolve?.(99)
    p1ReadmeResolve?.('Stale Readme One')
    await flushPromises()
    expect(detail.fileCount.value).toBe(4)
    expect(detail.readmeText.value).toBe('Readme Two')

    // Start deleteData on p2, then switch back to p1 before delete resolves
    detail.deleteData()
    currentPlugin.value = p1
    await flushPromises()
    expect(detail.readmeText.value).toBe('')
    expect(detail.fileCount.value).toBe(0)

    deleteResolvers.get('p2')?.('cannot delete p2')
    await flushPromises()
    expect(detail.deleteProblem.value).toBe('')
  })
})

describe('the slot places of a plugin page', () => {
  it('names each slot the plugin places entries in by the place the window gives it', () => {
    const plugin = createPluginInfo('p1', 'Plugin One', {
      contributions: [
        {
          kind: 'slots',
          items: [
            { text: 'fileTree.context', detail: 'Share', keys: '' },
            { text: 'titleBar.status', detail: 'Status', keys: '' },
          ],
        },
      ],
    })
    const installation = createInstallation({
      getSlotPlace: (slot) => (slot === 'fileTree.context' ? 'File Tree › Row menu' : ''),
    })

    const slotPlaces = useSlotPlaces({
      getManager: () => installation.plugin,
      getPlugin: () => plugin,
    })

    expect(slotPlaces.value).toStrictEqual({ 'fileTree.context': 'File Tree › Row menu' })
  })
})

describe('usePluginsList and useSettingsTab', () => {
  it('defaults non-boolean enabled setting to true and avoids echo updates on query change', async () => {
    const query = ref('initial')
    const updateQuery = vi.fn((next: string) => {
      query.value = next
    })
    const installation = createInstallation({
      getSetting: () => 'invalid-boolean',
    })
    const p1 = createPluginInfo('p1', 'P1')
    const list = usePluginsList({
      getSettings: () => installation.settings,
      getCatalog: () => [],
      getQuery: () => query.value,
      listPlugins: () => [p1],
      updateQuery,
    })

    expect(list.enabled.value).toStrictEqual({ p1: true })

    // External query update should not call updateQuery back
    query.value = 'from-parent'
    await flushPromises()
    expect(list.searchQuery.value).toBe('from-parent')
    expect(updateQuery).not.toHaveBeenCalled()

    // Local searchQuery change calls updateQuery
    list.searchQuery.value = 'from-input'
    await flushPromises()
    expect(updateQuery).toHaveBeenCalledExactlyOnceWith('from-input')
  })

  it('tracks uninstalled catalog plugins, retains lastSelected plugin across empty reads, and filters markedSetting', () => {
    const p1 = createPluginInfo('p1', 'P1')
    const plugins = ref<readonly PluginInfo[]>([p1])
    const catalog = ref([
      createCatalogEntry('cat.one', { isAvailable: true }),
      createCatalogEntry('cat.two', { isAvailable: true }),
    ])
    const installation = createInstallation({ plugins, catalog })
    const state = createSettingsState(installation, {
      initialPluginId: ref<string | null>('p1'),
      markedSetting: ref({ pluginId: 'other', setting: 'source' }),
    })

    const tab = useSettingsTab(state)
    expect(tab.selectedPlugin.value).toStrictEqual(p1)
    expect(tab.marked.value).toBeNull()

    state.markedSetting.value = { pluginId: 'p1', setting: 'source' }
    expect(tab.marked.value).toStrictEqual({ pluginId: 'p1', setting: 'source' })

    // Empty read keeps lastSelected while selectedPluginId still matches
    plugins.value = []
    expect(tab.selectedPlugin.value).toStrictEqual(p1)

    // Switching to an uninstalled catalog entry clears selectedPlugin and finds uninstalled
    tab.selectPlugin('cat.two')
    expect(tab.selectedPlugin.value).toBeUndefined()
    expect(tab.uninstalled.value?.id).toBe('cat.two')
  })
})
