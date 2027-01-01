/**
 * The whole phone as one screen in a story: Plex, the notes and the chats of the vault the core in memory opens with,
 * a note or a chat opened over them, the settings, and the floating bar. The notes, files and vaults come through
 * the real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it. A story
 * sets the trouble of the core in `trouble`, the vaults on the phone in `onPhone`, the phone behind the settings in `settings`, the recognized sentence in
 * `heard`, whether the system has still to ask for the microphone in `isMicrophoneUndecided`, the timer the recognized words and the words of a long answer arrive on in `timer`, the agent over the notes of the phone in `createAgent`, and the used percent of the allowance, not known
 * by default and read when the sheet of vaults or the subscription opens, in the control `usedPercent`.
 */
import type { Meta } from '@storybook/vue3-vite'
import { computed, ref, shallowRef } from 'vue'
import { browserKeyboard, browserTimer, type Timer } from '@numen/mobile-ui'
import type { NoteApi, NoteRequest } from '@/entities/note'
import type { Vault } from '@/entities/vault'
import type { Agent } from '@/features/agent-chat'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { SettingsScreen } from '@/pages/settings'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createSettingsPhone, createSubscription, type PhoneSetup } from '@/testing/settings/phone'
import { createStoryUsage } from '@/testing/usage'
import { createStoryThemes } from '@/testing/settings/storyThemes'
import { createChatAgent } from './fixtures/chats'
import type { StoryTrouble } from './fixtures/core'
import { createHistoryTransport } from './fixtures/history'
import { useListeningStandIn } from './fixtures/listening'
import { startPlex } from './fixtures/plex'
import { RECENT, type StoryVault } from './fixtures/vaults'
import { createStoryPhone } from './index'

const loadPhone = async (
  trouble: StoryTrouble = {},
  onPhone?: readonly StoryVault[],
  settings?: PhoneSetup,
) => {
  const phone = createStoryPhone(trouble, onPhone)
  if (trouble.subscription) await phone.subscription.read()
  if (trouble.aiPermission) await phone.aiPermission.load()
  const vault = shallowRef<Vault>(phone.getVault())
  const lastPath = ref<string | null>(null)
  const plexPath = ref<string | null>(null)
  const requested = shallowRef<NoteRequest | null>(null)
  const requestedTab = shallowRef<{ readonly tab: string } | null>(null)
  // The app reads the settings, which set the texts of the plugins, before it starts the plugins.
  const settingsPhone = createSettingsPhone({
    themes: createStoryThemes(),
    isBackedUp: !trouble.hasNoBackup,
    ...(trouble.subscription && { subscription: createSubscription(trouble.subscription) }),
    ...settings,
  })
  const plex = await startPlex({
    clients: phone.clients,
    transport: createHistoryTransport(),
    getVault: () => vault.value,
    openTab: (tab) => {
      requestedTab.value = { tab }
    },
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
    requestedTab,
    device,
    ...plex,
    settings: settingsPhone,
  }
}

type Phone = Awaited<ReturnType<typeof loadPhone>>

/** What a story of the phone sets by a control. */
export interface PhoneKnobs {
  usedPercent?: number
}

/** How a story draws the phone: loaded from its parameters, and drawn as the app draws it. */
export const PHONE_STORY: Omit<Meta<PhoneKnobs>, 'title'> = {
  argTypes: { usedPercent: { control: { type: 'range', min: 0, max: 100, step: 1 } } },
  loaders: [
    async ({ parameters }) => ({
      phone: await loadPhone(
        parameters['trouble'] as StoryTrouble | undefined,
        parameters['onPhone'] as readonly StoryVault[] | undefined,
        parameters['settings'] as PhoneSetup | undefined,
      ),
    }),
  ],
  render: (args, { loaded, parameters }) => ({
    components: { HomeScreen, PlexTab, SettingsScreen },
    setup: () => {
      const phone = loaded['phone'] as Phone
      const message = ref('')
      const createAgent = parameters['createAgent'] as ((notes: NoteApi) => Agent) | undefined
      const heard = parameters['heard'] as string | undefined
      const timer = parameters['timer'] as Timer | undefined
      const { listen, recognition, isRecording, getLevel } = useListeningStandIn(
        message,
        heard,
        timer,
      )
      const device = computed(() => ({
        ...phone.device,
        isMicrophoneUndecided: () => Promise.resolve(parameters['isMicrophoneUndecided'] === true),
        dictation: {
          recognition: recognition.value,
          isRecording: isRecording.value,
          getLevel,
          isFinishing: false,
        },
      }))
      const usage = createStoryUsage(() =>
        args.usedPercent === undefined
          ? undefined
          : { percent: args.usedPercent, resetsAt: '2027-01-12T12:00:00Z' },
      ).api
      const onVaultOpened = (opened: Vault) => {
        phone.lastPath.value = null
        phone.plexPath.value = null
        phone.requested.value = null
        phone.vault.value = opened
      }
      return {
        ...phone,
        answerTools: parameters['answerTools'],
        device,
        usage,
        message,
        agent: {
          ...createChatAgent(timer),
          ...createAgent?.(phone.notes),
          permission: phone.aiPermission,
        },
        listen,
        onVaultOpened,
      }
    },
    template: `
      <div data-testid="phone" :data-answer-tools="answerTools" style="position: relative; block-size: 100dvh; overflow: hidden">
        <HomeScreen :key="vault.id" v-model:message="message" :vault="vault" :notes="notes" :files="files"
          :menu="{ vaults, health, usage, subscription }" :identity="identity" :watch-vault="watch" :device="device" :agent="agent" :plugins="{ kinds: phone.kinds.value, styles: phone.styles, isLoading: false, failure: '', slots: phone.slots, requestedTab }" :requested="requested" :plex-path="lastPath"
          @focus="lastPath = $event" @vault-opened="onVaultOpened" @record="listen">
          <template #plex="{ showFailure }">
            <PlexTab :key="vault.id" :kinds="phone.kinds.value" :styles="phone.styles" :path="lastPath"
              :shown-path="plexPath" :watch="watch" :plugin-failure="failure" @change="phone.emitVaultChange" @plugin-failed="showFailure" />
          </template>
          <template #sync="{ stack, showFailure }">
            <SettingsScreen :apis="{ ...settings.apis, usage, health, aiPermission }" :stack="stack" @failure="showFailure" />
          </template>
        </HomeScreen>
      </div>
    `,
  }),
}
