/**
 * The whole phone as one screen: Plex, the notes and the chats of a made-up garden vault side by side, a note or a
 * chat opened over them, and the floating bar. The notes, files and vaults come from a core held in memory through
 * the real clients, and Plex is the real Plex plugin, started on the phone's plugin host as the app starts it.
 * Everything can be used: the capsule and a swipe switch the views, a row opens its note, the agent button opens the
 * message field (hold it to talk), an answer opens its chat, and the avatar opens the vaults. A phone with one empty
 * vault shows what Plex and the notes say then, and its first note made from there.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ref, shallowRef } from 'vue'
import { browserKeyboard, browserTimer } from '@numen/mobile-ui'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { Vault } from '@/entities/vault'
import { PlexTab } from '@/pages/plex'
import {
  CHATS,
  EMPTY_VAULTS,
  COMPUTE_LIMIT,
  SYNC_FAILURE,
  type StoryTrouble,
  type StoryVault,
  agent,
  createStoryPhone,
  startPlex,
  useListeningStandIn,
} from '@/testing/home'
import { HomeScreen } from '@/pages/home'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'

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

const meta: Meta = {
  title: 'Phone/Home screen',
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

export default meta
type Story = StoryObj

const getButton = (canvas: HTMLElement, name: string | RegExp) =>
  within(canvas).getByRole('button', { name })

const openView = async (canvas: HTMLElement, name: string) => {
  await userEvent.click(within(canvas).getByRole('button', { name }))
  await waitFor(() =>
    expect(within(canvas).getAllByRole('region', { name, hidden: true })[0]).not.toHaveAttribute(
      'inert',
    ),
  )
}

/** Plex around the garden: the real plugin draws the note in focus with its children and its jump. */
export const APhone: Story = {
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    for (const title of ['Garden', 'Tomatoes', 'Compost', 'Recipes']) {
      await waitFor(() => expect(plex.getAllByText(title).length).toBeGreaterThan(0))
    }
  },
}

/** The notes: the capsule moves its marker to Notes and the screens slide. */
export const TheNotes: Story = {
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const list = await within(canvasElement).findByTestId('note-list')
    await waitFor(() => expect(within(list).getByText('Tomatoes')).toBeVisible())
  },
}

/** A row opens its note over the views, with Back and Edit in the bar; Edit shows the Markdown, Back returns. */
export const OpensANote: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(canvas.getAllByRole('button', { name: /^Tomatoes/ })[0]!)
    await waitFor(() =>
      expect(canvas.getByRole('heading', { name: 'Tomatoes', level: 1 })).toBeVisible(),
    )
    await userEvent.click(getButton(canvasElement, 'Edit'))
    const markdown = canvas.getByRole('textbox', { name: 'Markdown of the note' })
    await expect((markdown as HTMLTextAreaElement).value).toContain('San Marzano')
    await userEvent.click(getButton(canvasElement, 'Done'))
    await userEvent.click(getButton(canvasElement, 'Back'))
    await waitFor(() =>
      expect(canvas.getByRole('region', { name: 'Views' })).not.toHaveAttribute('inert'),
    )
  },
}

/** A chat opened from the list: its turns, and the message field open from the start. */
export const AChat: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What to plant in March/ }))
    const page = within(await canvas.findByRole('region', { name: 'Page' }))
    await expect(
      await page.findByText(
        (_, element) =>
          element?.tagName === 'P' && /Peas, kale and spinach/u.test(element.textContent ?? ''),
      ),
    ).toBeVisible()
    await expect(
      canvas.getByRole('textbox', { name: 'Message to Numen' }).closest('[inert]'),
    ).toBeNull()
  },
}

/** The model of a chat: Heron at first, Wren once chosen in the sheet. */
export const AModel: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const body = within(canvasElement.ownerDocument.body)
    await openView(canvasElement, 'Chats')
    await userEvent.click(canvas.getByRole('button', { name: /What to plant in March/ }))
    await userEvent.click(await canvas.findByRole('button', { name: 'Model: Heron' }))
    const sheet = await body.findByRole('dialog', { name: 'Model' })
    await userEvent.click(within(sheet).getByRole('button', { name: /^Wren/ }))
    await expect(await canvas.findByRole('button', { name: 'Model: Wren' })).toBeVisible()
  },
}

/** A message sent from the views is answered in a card above the bar, and the card opens the chat. */
export const AnAnswer: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Ask Numen; hold to talk'))
    await userEvent.type(
      canvas.getByRole('textbox', { name: 'Message to Numen' }),
      'Add buy tomato seeds',
    )
    await userEvent.click(getButton(canvasElement, 'Send to Numen; hold to talk'))
    const answer = await canvas.findByRole('status')
    await expect(answer).toHaveTextContent('Added “Buy tomato seeds” to Seeds 2027')
    await userEvent.click(within(answer).getByRole('button', { name: /^Open the chat/ }))
    const page = await canvas.findByRole('region', { name: 'Page' })
    await waitFor(() => expect(within(page).getAllByText('Add buy tomato seeds')).toHaveLength(2))
  },
}

/** A search of the notes: Compost by its title, then Garden, whose text names the compost. */
export const ASearch: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Garden'))
    await userEvent.type(canvas.getByRole('searchbox'), 'compost')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() =>
      expect(
        within(list)
          .getAllByTestId('file-row')
          .map((row) => row.dataset['path']),
      ).toStrictEqual(['Beds/Compost.md', 'Garden.md']),
    )
  },
}

/** The avatar opens the vaults, headed by the reached chat limit of Numen Compute; choosing Work draws Work. */
export const TheVaults: Story = {
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Garden, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    await waitFor(() => expect(within(sheet).getByText(COMPUTE_LIMIT.text)).toBeVisible())
    await userEvent.click(within(sheet).getByRole('button', { name: /^Work/ }))
    await waitFor(() => expect(getButton(canvasElement, 'Work, switch vault')).toBeVisible())
  },
}

/** Sync stopped: one row on a tinted ground names what does not work, above the vaults. */
export const TheVaultsWhenSyncStops: Story = {
  parameters: { trouble: SYNC_FAILURE },
  play: async ({ canvasElement }) => {
    const body = within(canvasElement.ownerDocument.body)
    await userEvent.click(getButton(canvasElement, 'Garden, switch vault'))
    const sheet = await body.findByRole('dialog', { name: 'Vaults' })
    const status = await within(sheet).findByTestId('plugin-health')
    await expect(status).toHaveTextContent('Could not sign in')
    await expect(status).toHaveTextContent('Could not sync the vault «Garden»')
    await expect(within(sheet).queryByText(/look at the log/)).toBeNull()
  },
}

export const Dark: Story = {
  globals: { theme: 'dark' },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.ownerDocument.documentElement.dataset['theme']).toBe('dark')
  },
}

const EMPTY = { onPhone: EMPTY_VAULTS }

const typeTitle = async (canvas: HTMLElement, title: string) => {
  const field = within(canvas).getByRole('searchbox')
  await waitFor(() => expect(field).toHaveFocus())
  await userEvent.type(field, title)
}

/** A vault with no notes yet: Plex says so and offers to make the first note. */
export const AnEmptyVault: Story = {
  parameters: EMPTY,
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await expect(await plex.findByText('No notes in this vault')).toBeVisible()
    await expect(plex.getByRole('button', { name: 'Create note' })).toBeVisible()
  },
}

/** The notes of a vault with none say so in the same way. */
export const TheNotesOfAnEmptyVault: Story = {
  parameters: EMPTY,
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const empty = await within(canvasElement).findByTestId('notes-empty')
    await expect(empty).toHaveTextContent('No notes in this vault')
    await expect(within(empty).getByRole('button', { name: 'Create note' })).toBeVisible()
  },
}

/** A search that finds nothing in the notes offers to make a note of that title. */
export const ASearchThatFindsNothing: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Garden'))
    await userEvent.type(canvas.getByRole('searchbox'), 'Blueberries')
    const list = await canvas.findByTestId('note-list')
    await waitFor(() => expect(within(list).queryAllByTestId('file-row')).toHaveLength(0))
    await expect(within(list).getByTestId('create-note')).toHaveTextContent('Blueberries')
  },
}

/** Create note on the empty Plex asks for the title in the search; the note made is drawn in the middle. */
export const TheFirstNoteOnThePlex: Story = {
  parameters: EMPTY,
  play: async ({ canvasElement }) => {
    const plex = within(within(canvasElement).getByRole('region', { name: 'Plex' }))
    await userEvent.click(await plex.findByRole('button', { name: 'Create note' }))
    await typeTitle(canvasElement, 'First steps')
    const results = await within(canvasElement).findByRole('region', { name: 'Results' })
    await userEvent.click(within(results).getByTestId('create-note'))
    await waitFor(() => expect(plex.getAllByText('First steps').length).toBeGreaterThan(0))
    await expect(plex.queryByText('No notes in this vault')).toBeNull()
  },
}

/** Create note in the empty notes asks for the title in the search; the note made is listed. */
export const TheFirstNoteInTheNotes: Story = {
  parameters: EMPTY,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await openView(canvasElement, 'Notes')
    const empty = await canvas.findByTestId('notes-empty')
    await userEvent.click(within(empty).getByRole('button', { name: 'Create note' }))
    await typeTitle(canvasElement, 'First steps')
    await userEvent.click(within(await canvas.findByTestId('note-list')).getByTestId('create-note'))
    await waitFor(() =>
      expect(
        within(canvas.getByTestId('note-list'))
          .getAllByTestId('file-row')
          .map((row) => row.dataset['path']),
      ).toStrictEqual(['First steps.md']),
    )
    await expect(canvas.queryByTestId('notes-empty')).toBeNull()
  },
}
