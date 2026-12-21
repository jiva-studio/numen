/**
 * The whole phone as one screen in a story: Plex, the notes and the chats of the vault the core in memory opens with,
 * a note or a chat opened over them, and the floating bar. The notes, files and vaults come through the real clients,
 * and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it. A story sets the trouble
 * of the core in `trouble` and the vaults on the phone in `onPhone`.
 */
import type { Meta } from '@storybook/vue3-vite'
import { ref, shallowRef } from 'vue'
import { browserKeyboard, browserTimer } from '@numen/mobile-ui'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { Vault } from '@/entities/vault'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { CHATS, agent } from './fixtures/chats'
import type { StoryTrouble } from './fixtures/core'
import { useListeningStandIn } from './fixtures/listening'
import { startPlex } from './fixtures/plex'
import type { StoryVault } from './fixtures/vaults'
import { createStoryPhone } from './index'

const loadPhone = async (trouble: StoryTrouble = {}, onPhone?: readonly StoryVault[]) => {
  const phone = createStoryPhone(trouble, onPhone)
  const vault = shallowRef<Vault>(phone.getVault())
  const lastPath = ref<string | null>(null)
  const plexPath = ref<string | null>(null)
  const requested = shallowRef<{ readonly path: string } | null>(null)
  const newNoteRequest = shallowRef<object | null>(null)
  const plex = await startPlex({
    clients: phone.clients,
    lastPath,
    plexPath,
    open: (path) => {
      requested.value = { path }
    },
    askNewNote: () => {
      newNoteRequest.value = {}
    },
  })
  const device = { timer: browserTimer, keyboard: browserKeyboard, storage: createMemoryStorage() }
  return { ...phone, vault, lastPath, plexPath, requested, newNoteRequest, device, ...plex }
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
  render: (_args, { loaded }) => ({
    components: { HomeScreen, PlexTab },
    setup: () => {
      const phone = loaded['phone'] as Phone
      const message = ref('')
      const onVaultOpened = (opened: Vault) => {
        phone.lastPath.value = null
        phone.plexPath.value = null
        phone.requested.value = null
        phone.vault.value = opened
      }
      return {
        ...phone,
        message,
        chats: CHATS,
        agent,
        listen: useListeningStandIn(message),
        onVaultOpened,
      }
    },
    template: `
      <div style="position: relative; block-size: 100dvh; overflow: hidden">
        <HomeScreen :key="vault.id" v-model:message="message" :vault="vault" :notes="notes" :files="files"
          :menu="{ vaults, health }" :identity="identity" :watch-vault="watch" :device="device" :chats="chats" :agent="agent" :requested="requested" :plex-path="plexPath"
          :new-note-request="newNoteRequest"
          @focus="lastPath = $event" @vault-opened="onVaultOpened" @record="listen">
          <template #plex>
            <PlexTab :key="vault.id" :kinds="phone.kinds.value" :styles="phone.styles" :path="lastPath"
              :shown-path="plexPath" :watch="watch" :error-message="errors.join(' ')" @change="phone.emitVaultChange" />
          </template>
        </HomeScreen>
      </div>
    `,
  }),
}

/** The button of the phone named so. */
export const getButton = (canvas: HTMLElement, name: string | RegExp) =>
  within(canvas).getByRole('button', { name })

/** Switches to the view named so with the capsule, and waits until it takes touches. */
export const openView = async (canvas: HTMLElement, name: string) => {
  await userEvent.click(within(canvas).getByRole('button', { name }))
  await waitFor(() =>
    expect(within(canvas).getAllByRole('region', { name, hidden: true })[0]).not.toHaveAttribute(
      'inert',
    ),
  )
}
