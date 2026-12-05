import type { JsonObject } from '@/shared/api/json'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Select } from '@numen/ui'
import PluginDetail from './PluginDetail.vue'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import { createInstallation, createPluginInfo } from '@/testing/settings/installation'
import type { Installation } from '../../types'
import { getSettingAt as at } from '@/testing/settings/settingAt'
import type { PluginInfo, PluginSettingInfo, SettingEdit } from '@/entities/settings'
import type { PluginHealthItem } from '@/entities/plugin'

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

const createDetail = (
  plugin: PluginInfo,
  file: JsonObject = {},
  platform?: string,
  attachTo?: HTMLElement,
  health: readonly PluginHealthItem[] = [],
  getReadme?: (pluginId: string) => Promise<string>,
) => {
  const recordedWrites: SettingEdit[] = []
  const retryPlugin = vi.fn()
  const runCommand = vi.fn()
  const installation: Installation = createInstallation({
    items: ref(health),
    runCommand,
    getSetting: (path) => at(file, path),
    write: (edits) => {
      recordedWrites.push(...edits)
    },
    retryPlugin,
    plugins: ref([plugin]),
    ...(platform ? { getPlatform: () => platform } : {}),
    ...(getReadme ? { getReadme } : {}),
  })
  const wrapper = mount(PluginDetail, {
    props: {
      settings: installation.settings,
      manager: installation.plugin,
      connections: installation.connections,
      plugin,
    },
    ...(attachTo ? { attachTo } : {}),
  })
  return {
    wrapper,
    recordedWrites,
    retryPlugin,
    runCommand,
    installation,
  }
}

describe('PluginDetail with settings that follow one another', () => {
  const option = (value: string, title = '', detail = '') => ({ value, title, detail })
  const LINKED = createPluginInfo('test.linked', 'Linked', {
    settings: [
      {
        key: 'model',
        type: 'enum',
        title: 'Model',
        description: '',
        default: 'large',
        options: [option('large', 'Large'), option('small', 'Small')],
      },
      {
        key: 'language',
        type: 'enum',
        title: 'Language',
        description: 'Spoken language',
        default: undefined,
        optionsBy: {
          setting: 'model',
          options: {
            large: [
              option('auto', 'Detected by the model', 'Among 3 languages'),
              option('en', 'English'),
            ],
            small: [option('en', 'English')],
          },
        },
      },
      {
        key: 'provider',
        type: 'enum',
        title: 'Provider',
        description: '',
        default: 'local',
        options: [option('local'), option('remote')],
      },
      {
        key: 'url',
        type: 'string',
        title: 'URL',
        description: '',
        default: '',
        when: { setting: 'provider', is: ['remote'] },
      },
      {
        key: 'dictionary',
        type: 'file',
        title: 'Dictionary',
        description: 'One character per line',
        default: '',
        accept: ['.txt'],
      },
    ],
  })
  /** The plugin as the core answers it: the options, visibility and value it resolved, by key. */
  const resolveBy = (
    plugin: PluginInfo,
    resolved: Record<string, Partial<PluginSettingInfo>>,
  ): PluginInfo => ({
    ...plugin,
    settings: plugin.settings.map((one) => ({ ...one, ...resolved[one.key] })),
  })
  const findRow = (wrapper: ReturnType<typeof mount>, key: string) =>
    wrapper.findAllComponents(SettingRow).find((r) => r.props('at') === `test.linked-${key}`)

  it('lists the languages of the current model with detail subtitles and no origin text', () => {
    const { wrapper } = createDetail(
      resolveBy(LINKED, {
        language: {
          activeOptions: [
            option('auto', 'Detected by the model', 'Among 3 languages'),
            option('en', 'English'),
          ],
          isShown: true,
          value: 'auto',
        },
        url: { isShown: false },
      }),
    )
    const row = findRow(wrapper, 'language')!
    expect(row.findComponent(Select).props('choices')).toEqual([
      { id: 'auto', text: 'Detected by the model', detail: 'Among 3 languages' },
      { id: 'en', text: 'English' },
    ])
    expect(row.props('detail')).toBe('Spoken language')
    expect(row.find('.settings__origin').exists()).toBe(false)
  })

  it('shows the one language of a model as fixed', () => {
    const small = createDetail(
      resolveBy(LINKED, {
        language: { activeOptions: [option('en', 'English')], isShown: true, value: 'en' },
        url: { isShown: false },
      }),
      { 'test.linked': { model: 'small' } },
    )
    const row = findRow(small.wrapper, 'language')!
    expect(row.findComponent(Select).exists()).toBe(false)
    expect(row.find('.settings__fixed').text()).toBe('English')
  })

  it("falls back to the active option when a string setting holds another provider's value", () => {
    const embeddingsPlugin = createPluginInfo('md.numen.engines.embeddings', 'Embeddings', {
      settings: [
        {
          key: 'provider',
          type: 'enum',
          title: 'Provider',
          description: '',
          default: 'local',
          options: [option('local', 'Local'), option('openrouter', 'OpenRouter')],
        },
        {
          key: 'model',
          type: 'string',
          title: 'Model',
          description: '',
          default: 'Xenova/bge-m3',
          optionsBy: {
            setting: 'provider',
            options: {
              local: [
                option('Xenova/bge-m3', 'BGE-M3'),
                option('Xenova/multilingual-e5-small', 'E5 Small'),
              ],
              openrouter: [option('openai/text-embedding-3-small', 'OpenAI Small')],
            },
          },
        },
      ],
    })
    const { wrapper } = createDetail(
      resolveBy(embeddingsPlugin, {
        model: {
          activeOptions: [
            option('Xenova/bge-m3', 'BGE-M3'),
            option('Xenova/multilingual-e5-small', 'E5 Small'),
          ],
          isShown: true,
          value: 'Xenova/bge-m3',
        },
      }),
      {
        'md.numen.engines.embeddings': {
          provider: 'local',
          model: 'openai/text-embedding-3-small',
        },
      },
    )
    const row = wrapper
      .findAllComponents(SettingRow)
      .find((r) => r.props('at') === 'md.numen.engines.embeddings-model')!
    expect(row.findComponent(Select).props('modelValue')).toBe('Xenova/bge-m3')
  })

  it('shows provider settings only while the provider is selected', () => {
    const local = createDetail(resolveBy(LINKED, { url: { isShown: false } }))
    expect(findRow(local.wrapper, 'url')).toBeUndefined()

    const remote = createDetail(
      resolveBy(LINKED, { provider: { value: 'remote' }, url: { isShown: true } }),
      { 'test.linked': { provider: 'remote' } },
    )
    expect(findRow(remote.wrapper, 'url')).toBeDefined()
    const rowIds = remote.wrapper.findAllComponents(SettingRow).map((r) => r.props('at'))
    const providerIndex = rowIds.indexOf('test.linked-provider')
    const urlIndex = rowIds.indexOf('test.linked-url')
    expect(providerIndex).toBeGreaterThanOrEqual(0)
    expect(urlIndex).toBeGreaterThan(providerIndex)
  })

  it('chooses a path with the picker, says why it was not taken, and clears it', async () => {
    const { wrapper, installation, recordedWrites } = createDetail(LINKED, {
      'test.linked': { dictionary: '/home/a/dicts/ru/letters.txt' },
    })
    const choosePath = vi.fn(async () => 'letters.onnx: wrong type of file, expected .txt')
    installation.plugin.choosePath = choosePath
    const row = findRow(wrapper, 'dictionary')!
    const label = row.find('[data-testid="setting-path"]')
    expect(label.text()).toBe('…/ru/letters.txt')
    expect(label.attributes('title')).toBeUndefined()
    await label.trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')?.textContent?.trim()).toBe(
      '/home/a/dicts/ru/letters.txt',
    )
    await label.trigger('mouseleave')

    const [choose, clear] = row.find('.settings__value').findAll('button')
    await choose!.trigger('click')
    await flushPromises()
    expect(choosePath).toHaveBeenCalledWith('test.linked', 'dictionary')
    expect(row.find('[role="alert"]').text()).toContain('wrong type of file')

    await clear!.trigger('click')
    expect(recordedWrites).toContainEqual({
      at: ['test.linked', 'dictionary'],
      value: '""',
    })
  })

  it('hides the path label when no path is chosen and lists each path of a multiple setting', async () => {
    const emptyDetail = createDetail(LINKED)
    const emptyRow = findRow(emptyDetail.wrapper, 'dictionary')!
    expect(emptyRow.find('[data-testid="setting-path"]').exists()).toBe(false)

    const acpPlugin: PluginInfo = {
      ...createPluginInfo('test.acp', 'ACP Agents'),
      settings: [
        {
          key: 'programs',
          type: 'file',
          multiple: true,
          title: 'Programs',
          description: '',
          default: '/usr/local/bin/gemini\n/usr/local/bin/opencode',
        },
      ],
    }
    const acpDetail = createDetail(acpPlugin)
    const acpRow = acpDetail.wrapper.findAllComponents(SettingRow)[0]!
    const autoFound = acpRow.findAll('[data-testid="setting-path"]')
    expect(autoFound).toHaveLength(2)
    expect(autoFound[0]!.text()).toBe('/usr/local/bin/gemini')
    expect(autoFound[1]!.text()).toBe('/usr/local/bin/opencode')
    const acpClearButtons = acpRow
      .findAll('button')
      .filter((btn) => btn.attributes('aria-label') === 'Clear')
    expect(acpClearButtons).toHaveLength(2)
    await acpClearButtons[0]!.trigger('click')
    expect(acpDetail.recordedWrites).toContainEqual({
      at: ['test.acp', 'programs'],
      value: '"/usr/local/bin/opencode"',
    })
    const addButton = acpRow.findAll('button').find((btn) => btn.text() === 'Add…')
    expect(addButton).toBeDefined()
  })

  const createPathPlugin = (multiple: boolean): PluginInfo => ({
    ...createPluginInfo('test.paths', 'Paths'),
    settings: [
      {
        key: 'executablePath',
        type: 'file',
        ...(multiple ? { multiple: true } : {}),
        title: 'Executable Paths',
        description: '',
        default: '',
      },
    ],
  })

  it('draws a file setting that is not multiple as one path, whatever its title and key', () => {
    const { wrapper } = createDetail(createPathPlugin(false), {
      'test.paths': { executablePath: '/opt/one\n/opt/two' },
    })
    const row = wrapper.findAllComponents(SettingRow)[0]!

    expect(row.findAll('[data-testid="setting-path"]')).toHaveLength(1)
    expect(row.findAll('button').map((btn) => btn.text())).not.toContain('Add…')
  })

  /** Chooses /opt/two in the picker, which the host stores in place of the setting's value. */
  const chooseSecondPath = async (multiple: boolean) => {
    const stored = { executablePath: '/opt/one' }
    const detail = createDetail(createPathPlugin(multiple), { 'test.paths': stored })
    detail.installation.plugin.choosePath = vi.fn(async () => {
      stored.executablePath = '/opt/two'
      return ''
    })
    const row = detail.wrapper.findAllComponents(SettingRow)[0]!
    const label = multiple ? 'Add…' : 'Choose…'
    await row
      .findAll('button')
      .find((btn) => btn.text() === label)!
      .trigger('click')
    await flushPromises()
    return detail.recordedWrites
  }

  it('adds the chosen path to the paths a multiple setting holds', async () => {
    expect(await chooseSecondPath(true)).toContainEqual({
      at: ['test.paths', 'executablePath'],
      value: '"/opt/one\\n/opt/two"',
    })
  })

  it('replaces the path of a setting that is not multiple', async () => {
    expect(await chooseSecondPath(false)).toStrictEqual([])
  })
})
