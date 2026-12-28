/**
 * An installation of the plugins of the repository, with two values changed, one plugin turned off
 * and one suspended.
 */
import { computed, ref, shallowReactive } from 'vue'
import { asValue } from '@numen/result'
import type { PluginHealthItem } from '@/entities/plugin'
import type { PluginInfo, SettingEdit } from '@/entities/settings'
import type { JsonValue } from '@/shared/api/json'
import { createInstallation } from './installation'
import {
  SHIPPED_CATALOG,
  SHIPPED_PLUGINS,
  SHIPPED_READMES,
  setShippedLocales,
} from './shippedPlugins'

type Installation = ReturnType<typeof createInstallation>

/** Document OCR suspended after a failed start. */
const HEALTH: readonly PluginHealthItem[] = [
  {
    pluginId: 'md.numen.engines.ocr',
    key: 'start',
    severity: 'error',
    text: 'The engine exited while starting: the model file pp-ocrv6-tiny.onnx is missing.',
    detail: 'open models/pp-ocrv6-tiny.onnx: no such file or directory',
    params: {},
  },
]

/** What numen.json holds: EPUB Book Reader turned off and two values changed from their defaults. */
const VALUES = shallowReactive(
  new Map<string, JsonValue>([
    ['md.numen.readers.epub/enabled', false],
    ['md.numen.agents.numen/temperature', 0.4],
    ['md.numen.tools.media.importer/copyMaxSizeMb', 2000],
  ]),
)

const readValue = (path: readonly string[]) => VALUES.get(path.join('/'))

const writeValues = (edits: readonly SettingEdit[]) => {
  for (const edit of edits) VALUES.set(edit.at.join('/'), JSON.parse(edit.value))
}

const APP_SETTINGS: Installation['settings']['app'] = ref([
  {
    key: 'appearance.theme',
    type: 'enum',
    title: 'Theme',
    description: 'The stylesheet the window is drawn with.',
    default: 'preset:numen',
    optionsFrom: 'themes',
    preview: true,
    activeOptions: [
      { value: 'preset:numen', title: 'numen', detail: '' },
      { value: 'preset:dracula', title: 'dracula', detail: '' },
    ],
    isShown: true,
    value: 'preset:numen',
  },
  {
    key: 'appearance.textScale',
    type: 'range',
    title: 'Reading size',
    description: 'Scale of note and book text. 1 is the default.',
    default: 1,
    min: 0.8,
    max: 1.75,
    step: 0.1,
    preview: true,
    isShown: true,
    value: 1.25,
  },
])

const withShownSettings = (plugin: PluginInfo): PluginInfo => {
  const valueOf = (key: string) =>
    VALUES.get(`${plugin.id}/${key}`) ?? plugin.settings.find((one) => one.key === key)?.default
  return {
    ...plugin,
    settings: plugin.settings.map((one) => ({
      ...one,
      isShown:
        one.when === undefined || one.when.is.includes(String(valueOf(one.when.setting) ?? '')),
    })),
  }
}

/** The places of the slots the shipped plugins draw, as the window names them. */
const SLOT_PLACES = new Map([['fileTree.context', 'File Tree Explorer › Row menu']])

/** The installation with every shipped plugin, over the settings and the health above. */
export const createShippedInstallation = (
  getAudits: Installation['plugin']['getAudits'] = () => Promise.resolve(asValue([])),
  getReport?: Installation['plugin']['getReport'],
): Installation => {
  setShippedLocales()
  return createInstallation({
    getSetting: readValue,
    write: writeValues,
    app: APP_SETTINGS,
    plugins: computed<readonly PluginInfo[]>(() => SHIPPED_PLUGINS.value.map(withShownSettings)),
    catalog: ref(SHIPPED_CATALOG),
    getAudits,
    ...(getReport ? { getReport } : {}),
    getSlotPlace: (slot) => SLOT_PLACES.get(slot) ?? '',
    getReadme: (pluginId) => Promise.resolve(SHIPPED_READMES[pluginId] ?? ''),
    getPluginData: () => Promise.resolve(42),
    items: ref(HEALTH),
  })
}
