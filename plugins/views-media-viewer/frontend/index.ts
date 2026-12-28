import { AudioLines } from '@lucide/vue'
import { shallowReactive } from 'vue'
import {
  definePlugin,
  getFileStem,
  isNotePath,
  type HostServices,
  type PluginContext,
} from '@numen/plugin-sdk'
import { createRecorderTab } from './api/saveRecording'
import { t } from './lib/t'
import MediaTab from './ui/MediaTab.vue'
import RecordingTab from './ui/RecordingTab.vue'
import MediaRecordingTab from './ui/MediaRecordingTab.vue'
import { createRecordings } from './api/wire'
import { withRecordings } from './ui/withRecordings'

export { RecordingTab, MediaRecordingTab }

/** The tab kind in which a new recording is made. */
export const RECORDER = 'recording'

/** The tab kind a note with media opens in, as the manifest's when condition selects it. */
export const MEDIA = 'media'

/** What a note's tab holds: the path of the note. */
interface MediaTabState {
  path: string
}

export function activate(plugin: PluginContext, host: HostServices): void {
  const { recordings, refresh } = createRecordings({
    tasks: host.work.tasks,
    texts: host.vault.texts,
    notes: host.vault.notes,
    commands: host.ui.commands,
  })
  host.events.onVaultChange?.((event) => refresh(event.paths ?? []))
  plugin.register.addReader({
    id: 'media-viewer',
    component: withRecordings(RecordingTab, recordings),
    title: 'Audio Player',
    icon: AudioLines,
    capabilities: ['recording', 'media', 'audio'],
  })

  plugin.register.addTabKind({
    kind: RECORDER,
    open: (folder) => createRecorderTab(folder, host),
    component: MediaRecordingTab,
    getTitle: () => t('recorder.title'),
  })

  plugin.register.addTabKind<MediaTabState>({
    kind: MEDIA,
    component: withRecordings(MediaTab, recordings),
    open: (path) => shallowReactive({ path }),
    canShow: isNotePath,
    navigate: (state, path) => {
      if (path) state.path = path
    },
    getTitle: (state) => getFileStem(state.path),
    getIdentity: (path) => path,
    getTarget: (state) => ({ path: state.path, file: state.path, title: getFileStem(state.path) }),
    getOpenTab: (state) => ({ path: state.path }),
  })

  plugin.register.addCommand({
    id: 'recording.create',
    handler: async (target) => {
      const folder = target.isFolder ? target.path : target.path.split('/').slice(0, -1).join('/')
      await host.tabs.open?.(RECORDER, folder)
    },
  })
}

export default definePlugin({
  activate,
})
