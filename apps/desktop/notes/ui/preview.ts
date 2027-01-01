import { createApp, h } from 'vue'
import { setLanguage } from '@numen/ui'
import { createPluginHost, NO_COMMANDS, NO_KINDS, NO_PLUGINS, NO_SLOTS, NO_TABS, NO_VAULT, NO_WINDOW, NO_WORK } from '@numen/plugin-host'
import { createSettingsStore } from '@/entities/settings'
import { createShortcutSettings, ShortcutsPage } from '@/features/hotkeys'
import '@numen/ui/styles.css'
import '@numen/workbench/styles.css'
import './.storybook/preview.css'

setLanguage('ru')
const host = createPluginHost({
  window: { ...NO_WINDOW, target: 'desktop.notes' },
  plugins: NO_PLUGINS,
  commands: NO_COMMANDS,
  kinds: { ...NO_KINDS, registerKind: () => () => undefined },
  tabs: { ...NO_TABS, openTab: async () => 'tab-1' },
  slots: NO_SLOTS,
  vault: NO_VAULT,
  work: NO_WORK,
})
const settings = createSettingsStore({
  getSettings: async () => ({ written: '{}', path: 'numen.json', version: 0n }),
  updateSettings: async ([edit]) => ({
    written: JSON.stringify({ app: { shortcuts: { bindings: JSON.parse(edit.value) } } }),
    version: 1n,
  }),
}, console.error)
const plugins = [
  { id: 'md.numen.views.file-tree', name: 'Дерево файлов', command: 'tree.open', title: 'Открыть дерево файлов', key: 'mod+shift+e' },
  { id: 'md.numen.views.agent-chat', name: 'Чат', command: 'chat.open', title: 'Открыть чат', key: 'mod+shift+a' },
  { id: 'md.numen.views.plex-graph', name: 'Plex', command: 'graph.open', title: 'Открыть граф', key: 'mod+shift+x' },
]
settings.state.plugins.value = plugins.map(({ id, name }) => ({ id, name, settings: [] }))
const registry = host.keybindings.registry
for (const plugin of plugins) registry.register(plugin.id, [{ command: plugin.command, key: plugin.key }])
const commands = [
  ...plugins.map(({ id, command, title }) => ({ id: id + ':' + command, text: title })),
  { id: 'app:note.rename', text: 'Переименовать' },
  { id: 'app:vault.search', text: 'Поиск в хранилище' },
  { id: 'app:tab.close', text: 'Закрыть вкладку' },
  { id: 'app:note.create', text: 'Создать заметку' },
]
const shortcuts = createShortcutSettings({
  registry, settings,
  listCommands: () => commands.map((one) => ({ ...one, group: 'window', isAvailable: () => true })),
  isMac: () => false,
  getTarget: () => ({}),
  runs: { canRun: () => true, reportCannotRun: () => undefined },
})
createApp({ render: () => h(ShortcutsPage, { settings: shortcuts }) }).mount('#app')
