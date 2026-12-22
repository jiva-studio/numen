/**
 * The whole phone as one screen in a story: Plex, the notes and the chats of the vault the core in memory opens with,
 * a note or a chat opened over them, the settings, and the floating bar. The notes, files and vaults come through
 * the real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it. A story
 * sets the trouble of the core in `trouble`, the vaults on the phone in `onPhone`, the sentence the phone hears in
 * `heard`, and the agent over the notes of the phone in `createAgent`.
 */
import type { Meta } from '@storybook/vue3-vite'
import { ref, shallowRef } from 'vue'
import { browserKeyboard, browserTimer } from '@numen/mobile-ui'
import type { NoteApi, NoteRequest } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import type { Agent } from '@/features/agent-chat'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { SettingsScreen } from '@/pages/settings'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createSettingsPhone } from '@/testing/settings/phone'
import { createStoryThemes } from '@/testing/settings/storyThemes'
import { CHATS, agent } from './fixtures/chats'
import type { StoryTrouble } from './fixtures/core'
import { useListeningStandIn } from './fixtures/listening'
import { startPlex } from './fixtures/plex'
import { RECENT, type StoryVault } from './fixtures/vaults'
import { createStoryPhone } from './index'

const loadPhone = async (trouble: StoryTrouble = {}, onPhone?: readonly StoryVault[]) => {
  const phone = createStoryPhone(trouble, onPhone)
  const vault = shallowRef<Vault>(phone.getVault())
  const lastPath = ref<string | null>(null)
  const plexPath = ref<string | null>(null)
  const requested = shallowRef<NoteRequest | null>(null)
  const plex = await startPlex({
    clients: phone.clients,
    getEntries: phone.getEntries,
    lastPath,
    plexPath,
    open: (path) => {
      requested.value = { path }
    },
    askNewNote: () => {
      requested.value = { isNewNote: true }
    },
  })
  const device = {
    timer: browserTimer,
    keyboard: browserKeyboard,
    storage: createMemoryStorage(RECENT),
  }
  return {
    ...phone,
    vault,
    lastPath,
    plexPath,
    requested,
    device,
    ...plex,
    settings: await createSettingsPhone({ themes: createStoryThemes() }),
  }
}

type Phone = Awaited<ReturnType<typeof loadPhone>>

/** How a story draws the phone: loaded from its parameters, and drawn as the app draws it. */
export const PHONE_STORY: Omit<Meta, 'title'> = {
  loaders: [
    async ({ parameters }) => ({
      phone: await loadPhone(
        parameters['trouble'] as StoryTrouble | undefined,
        parameters['onPhone'] as readonly StoryVault[] | undefined,
      ),
    }),
  ],
  render: (_args, { loaded, parameters }) => ({
    components: { HomeScreen, PlexTab, SettingsScreen },
    setup: () => {
      const phone = loaded['phone'] as Phone
      const message = ref('')
      const createAgent = parameters['createAgent'] as ((notes: NoteApi) => Agent) | undefined
      const onVaultOpened = (opened: Vault) => {
        phone.lastPath.value = null
        phone.plexPath.value = null
        phone.requested.value = null
        phone.vault.value = opened
      }
      return {
        ...phone,
        message,
        CHATS,
        agent: createAgent?.(phone.notes) ?? agent,
        listen: useListeningStandIn(message, parameters['heard'] as string | undefined),
        onVaultOpened,
      }
    },
    template: `
      <div style="position: relative; block-size: 100dvh; overflow: hidden">
        <HomeScreen :key="vault.id" v-model:message="message" :vault="vault" :notes="notes" :files="files"
          :menu="{ vaults, health }" :identity="identity" :watch-vault="watch" :device="device" :chats="CHATS" :agent="agent" :requested="requested" :plex-path="plexPath"
          @focus="lastPath = $event" @vault-opened="onVaultOpened" @record="listen">
          <template #plex>
            <PlexTab :key="vault.id" :kinds="phone.kinds.value" :styles="phone.styles" :path="lastPath"
              :shown-path="plexPath" :watch="watch" :error-message="errors.join(' ')" @change="phone.emitVaultChange" />
          </template>
          <template #sync="{ start, close }">
            <SettingsScreen :apis="settings.apis" :start="start" @close="close" />
          </template>
        </HomeScreen>
      </div>
    `,
  }),
}
