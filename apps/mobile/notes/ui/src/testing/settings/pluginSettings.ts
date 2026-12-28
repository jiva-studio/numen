/** The settings of the plugins for the stories of the settings, kept in memory behind the real client. */
import { Code, ConnectError } from '@connectrpc/connect'
import { createSettingsRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginSettingsApi } from '@/entities/plugin-settings'
import { PLUGIN_LOCALES } from '@/testing/home/fixtures/pluginFiles'
import { LANGUAGE_SETTING } from './phoneSettings'

/** The settings the plugins of the phone declare, as their manifests do. */
const DECLARING = [
  {
    id: 'md.numen.sync',
    name: 'Numen Sync',
    settings: [
      {
        key: 'downloadOnDemand',
        type: 'boolean',
        title: 'Keep big files in the cloud',
        description: 'Downloads a big file only when you open it',
        value: true,
      },
      {
        key: 'syncIntervalSeconds',
        type: 'number',
        title: 'Sync interval',
        description: 'Seconds between checks while the server is not heard',
        value: 60,
      },
      {
        key: 'removalDelaySeconds',
        type: 'number',
        title: 'Removal delay',
        description: 'How long a removed file is watched before the removal is sent',
        value: 86_400,
      },
    ],
  },
  {
    id: 'md.numen.views.plex.graph',
    name: 'Plex Graph',
    settings: [
      {
        key: 'references',
        type: 'enum',
        title: 'References',
        description: 'Notes linked in the text, by direction',
        value: 'both',
      },
      {
        key: 'activateCreated',
        type: 'boolean',
        title: 'Activate a created note',
        description: 'Make a note active after it is created in the plex',
        value: true,
      },
      {
        key: 'activateLinked',
        type: 'boolean',
        title: 'Activate a linked note',
        description: 'Make a note active after a link to it is created in the plex',
        value: false,
      },
      {
        key: 'showPills',
        type: 'boolean',
        title: 'Pill background',
        description: 'Draw a pill behind each title',
        value: true,
      },
      {
        key: 'alignToGrid',
        type: 'boolean',
        title: 'Align notes to a grid',
        description: 'Keep the notes of a side in rows, whatever views they carry',
        value: false,
      },
      {
        key: 'lineThickness',
        type: 'range',
        title: 'Line thickness',
        description: 'Width of the lines between notes, in pixels.',
        value: 2,
      },
      {
        key: 'animationLength',
        type: 'range',
        title: 'Animation',
        description: 'Time to move to another note, in ms; 0 is instant',
        value: 420,
      },
    ],
  },
  {
    id: 'md.numen.engines.embeddings',
    name: 'Vector Embeddings',
    settings: [
      {
        key: 'minChunkLength',
        type: 'number',
        title: 'Smallest piece of text to index for meaning',
        description: '',
        value: 40,
      },
      {
        key: 'chunkTokens',
        type: 'number',
        title: 'Longest chunk of a note, in tokens',
        description: '',
        value: 256,
      },
    ],
  },
  {
    id: 'md.numen.agents.chat.history',
    name: 'Chat History',
    settings: [
      {
        key: 'searchEnabled',
        type: 'boolean',
        title: 'Index chats',
        description: 'Make chat history searchable',
        value: true,
      },
      {
        key: 'toolsEnabled',
        type: 'boolean',
        title: 'List chats',
        description: 'Let agents list saved chats',
        value: true,
      },
    ],
  },
  {
    id: 'md.numen.agents.numen',
    name: 'Numen Agent',
    settings: [
      {
        key: 'temperature',
        type: 'range',
        title: 'Temperature',
        description: 'Lower is steadier, higher is more varied',
        value: 0.7,
      },
      {
        key: 'maxSteps',
        type: 'number',
        title: 'Max Steps',
        description: 'Most model requests one task may make',
        value: 25,
      },
    ],
  },
] as const

/** The settings of the application the phone reads, with the options the plugins of the phone give. */
const APP_SETTINGS = [
  {
    key: 'speech.provider',
    type: 'enum',
    title: 'Speech recognition',
    optionsFrom: 'providers:speech.dictate',
    activeOptions: [
      { value: 'md.numen.engines.speech', title: 'On this device' },
      { value: 'md.numen.compute', title: 'Numen Compute' },
    ],
    value: 'md.numen.engines.speech',
  },
  {
    key: 'speech.language',
    type: 'enum',
    title: 'Dictation language',
    optionsFrom: 'languages:speech.dictate',
    activeOptions: ['en', 'pt-BR', 'ru', 'sr'].map((value) => ({ value, title: value })),
    value: 'en',
  },
] as const

/** Each write fails as a lost connection while `isWriteFailing`. */
export function createPluginSettings(isWriteFailing: boolean) {
  const values: Partial<Record<string, Record<string, unknown>>> = {}
  const transport = createCoreTransport({
    settingsService: {
      getSettings: () => ({
        app: [
          LANGUAGE_SETTING,
          ...APP_SETTINGS.map(({ value, activeOptions, ...setting }) => ({
            ...setting,
            activeOptions: [...activeOptions],
            valueJson: JSON.stringify(values['app']?.[setting.key] ?? value),
          })),
        ],
        plugins: [
          ...PLUGIN_LOCALES.filter(({ id }) => DECLARING.every((plugin) => plugin.id !== id)),
          ...DECLARING.map((plugin) => ({
            id: plugin.id,
            name: plugin.name,
            locales: PLUGIN_LOCALES.find(({ id }) => id === plugin.id)?.locales ?? {},
            settings: plugin.settings.map(({ value, ...setting }) => ({
              ...setting,
              valueJson: JSON.stringify(values[plugin.id]?.[setting.key] ?? value),
            })),
          })),
        ],
      }),
      writeSettings: (request) => {
        if (isWriteFailing) throw new ConnectError('the core stopped', Code.Unknown)
        for (const { keyPath, value } of request.settings) {
          const [owner = '', ...rest] = keyPath
          const key = rest.join('.')
          values[owner] = { ...values[owner], [key]: JSON.parse(value) as unknown }
        }
        return {}
      },
    },
  })
  return createPluginSettingsApi({ settings: createSettingsRpc(transport) })
}
