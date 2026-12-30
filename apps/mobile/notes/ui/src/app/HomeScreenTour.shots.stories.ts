/** The phone as the video shows it: tools/promo drives this story and takes the pictures. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { computed, ref, shallowRef } from 'vue'
import { browserKeyboard, browserTimer } from '@numen/mobile-ui'
import type { NoteRequest } from '@/entities/note'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { agent } from '@/testing/home/fixtures/chats'
import { createChatsArchive } from '@/testing/home/fixtures/chatsArchive'
import { startPlex } from '@/testing/home/fixtures/plex'
import { REQUESTS, TOUR_VAULTS, WORD_TIMES, createTourAgent } from '@/testing/home/fixtures/tour'
import { createStoryPhone } from '@/testing/home'

const loadTour = async () => {
  const phone = createStoryPhone({ health: [] }, TOUR_VAULTS)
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
  return { ...phone, vault: phone.getVault(), lastPath, plexPath, requested, ...plex }
}

const useSpeech = () => {
  const message = ref('')
  const recognition = shallowRef<{ draft: string; start: number }>()
  const isRecording = ref(false)
  let spoken = 0
  const listen = (step: 'start' | 'stop' | 'cancel') => {
    isRecording.value = step === 'start'
    if (step !== 'start') return
    const words = (REQUESTS[spoken] ?? '').split(' ')
    const times = WORD_TIMES[spoken] ?? []
    spoken += 1
    for (const [index, time] of times.entries())
      setTimeout(() => {
        message.value = words.slice(0, index + 1).join(' ')
        recognition.value = { draft: message.value, start: 0 }
      }, time)
  }
  return { message, recognition, isRecording, listen }
}

const meta: Meta = {
  title: 'Screenshots/Phone/Video/Tour',
  loaders: [async () => ({ tour: await loadTour() })],
  render: (_args, { loaded }) => ({
    components: { HomeScreen, PlexTab },
    setup: () => {
      const tour = loaded['tour'] as Awaited<ReturnType<typeof loadTour>>
      const { message, recognition, isRecording, listen } = useSpeech()
      const base = {
        timer: browserTimer,
        keyboard: browserKeyboard,
        storage: createMemoryStorage(),
      }
      const device = computed(() => ({
        ...base,
        dictation: {
          recognition: recognition.value,
          isRecording: isRecording.value,
          isFinishing: false,
        },
      }))
      const tourAgent = {
        ...createTourAgent(tour.clients, agent.listModels),
        createChatHistory: () => createChatsArchive([]),
        permission: tour.aiPermission,
      }
      return { ...tour, message, listen, device, tourAgent }
    },
    template: `
      <div style="position: relative; block-size: 100dvh; overflow: hidden">
        <HomeScreen v-model:message="message" :vault="vault" :notes="notes" :files="files" :menu="{ vaults, health, usage, subscription, sync }"
          :identity="identity" :watch-vault="watch" :device="device" :agent="tourAgent"
          :plugins="{ kinds: phone.kinds.value, styles: phone.styles, isLoading: false, failure: '' }" :requested="requested"
          :plex-path="plexPath" @focus="lastPath = $event" @record="listen">
          <template #plex="{ showFailure }">
            <PlexTab :kinds="phone.kinds.value" :styles="phone.styles" :path="lastPath" :shown-path="plexPath"
              :watch="watch" :plugin-failure="failure" @change="phone.emitVaultChange" @plugin-failed="showFailure" />
          </template>
        </HomeScreen>
      </div>
    `,
  }),
}

export default meta

export const Tour: StoryObj = {}
