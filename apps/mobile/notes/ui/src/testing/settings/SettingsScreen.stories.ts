/**
 * The settings of the phone over a phone kept in memory: the identity, the vaults of the phone and the synced vaults,
 * semantic search and the settings the plugins declare; the subscription has its own file. Every screen is a story, and a tap moves
 * between them as on the phone.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { COMPUTE_LIMIT } from '@/testing/home'
import { createSubscription, type createSettingsPhone } from './phone'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Screens/Phone/Settings/Settings screen', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

/** The first page: the identity and the subscription, then the other sections, each with its current value. */
export const Root: Story = {}

const THREE_PROBLEMS = {
  isBackedUp: false,
  subscription: createSubscription('readOnly'),
  health: [COMPUTE_LIMIT],
}

/** What does not work, stacked above the sections: an ended subscription, a reached limit and the missing backup. */
export const RootWithProblems: Story = { args: { setup: THREE_PROBLEMS } }

/** The stack spread: each problem in full, one under another. */
export const RootWithProblemsSpread: Story = {
  args: { setup: THREE_PROBLEMS },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: '+2 more' }))
    await waitFor(() => expect(canvas.getByText(/bring it back if this phone is lost\.$/)).toBeVisible())
  },
}

/** No identity: what Numen Sync needs, and the pages that create it or restore it. */
export const AccountNone: Story = { args: { setup: { hasIdentity: false }, start: ['account'] } }

/** An identity whose recovery words were checked, and its devices, each with the first and the last group of its fingerprint. */
export const Account: Story = { args: { start: ['account'] } }

/** A device that joined the identity yesterday, noted above the devices until the page is left once. */
export const AccountJoined: Story = {
  args: { setup: { hasJoinedDevice: true }, start: ['account'] },
  play: async ({ canvasElement }) => {
    await expect(
      await getCanvas(canvasElement).findByText(/^Studio iMac joined the identity \d{1,2} \w+( \d{4})?\. If it was not you, restore with the recovery words\.$/),
    ).toBeVisible()
  },
}

/** This device opens a sheet with its whole fingerprint, in lines of four groups, and no removal. */
export const AccountThisDevice: Story = {
  args: { start: ['account'] },
  play: async ({ canvasElement }) => {
    await userEvent.click(await getCanvas(canvasElement).findByRole('button', { name: /Pixel 8/ }))
    const fingerprint = await within(document.body).findByTestId('device-fingerprint')
    await waitFor(() => expect(fingerprint).toBeVisible())
  },
}

/** Delete identity asks first, in the alarm colour. */
export const AccountDeleteIdentity: Story = {
  args: { start: ['account'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Delete identity/ }))
    const remove = await within(document.body).findByRole('button', { name: 'Delete' })
    await waitFor(() => expect(remove).toBeVisible())
  },
}

/** Delete cloud data asks first, in the alarm colour, what the deletion removes and what stays. */
export const AccountDeleteCloudData: Story = {
  args: { start: ['account'] },
  play: async ({ canvasElement }) => {
    await userEvent.click(await getCanvas(canvasElement).findByRole('button', { name: /Delete cloud data/ }))
    const remove = await within(document.body).findByRole('button', { name: 'Delete' })
    await waitFor(() => expect(remove).toBeVisible())
  },
}

/** Once the cloud data is deleted, the page says so and offers its deletion no more. */
export const AccountCloudDataDeleted: Story = {
  args: { start: ['account'] },
  play: async (context) => {
    await AccountDeleteCloudData.play?.(context)
    await userEvent.click(within(document.body).getByRole('button', { name: 'Delete' }))
    await expect(
      await getCanvas(context.canvasElement).findByText('The cloud data of this identity is deleted. Syncing is stopped.'),
    ).toBeVisible()
  },
}

/** Create identity shows the new words with Save, Copy and Written down beside Back. */
export const AccountCreate: Story = {
  args: { setup: { hasIdentity: false }, start: ['account'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Create identity/ }))
    await expect(await canvas.findByTestId('recovery-words')).toBeVisible()
    await waitFor(() => expect(canvas.getByRole('button', { name: 'Written down' })).toBeVisible())
  },
}

/** Written down moves to the check of three of the words. */
export const AccountCheck: Story = {
  args: { setup: { hasIdentity: false }, start: ['account'] },
  play: async (context) => {
    await AccountCreate.play?.(context)
    const canvas = getCanvas(context.canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Written down' }))
    await expect(await canvas.findByRole('heading', { name: 'Check the words' })).toBeVisible()
    await expect(canvas.getAllByRole('textbox')).toHaveLength(3)
  },
}

/** The restore from the 12 words, with the count of the words typed. */
export const AccountRestore: Story = {
  args: { setup: { hasIdentity: false }, start: ['account'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Restore from words/ }))
    await userEvent.type(await canvas.findByRole('textbox'), 'garden copper river')
    await expect(await canvas.findByText(/3/)).toBeVisible()
  },
}

/** Link a new device shows the QR code of the phone for the camera of the other device. */
export const AccountLink: Story = {
  args: { start: ['account'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Link a new device/ }))
    const code = await canvas.findByRole('img', { name: 'QR code' }, { timeout: 3000 })
    await waitFor(() => expect(code).toBeVisible())
  },
}

/** The computer that scanned the code is asked about, with its fingerprint to compare. */
export const AccountLinkAsks: Story = {
  args: { start: ['account'] },
  play: async (context) => {
    await AccountLink.play?.(context)
    const phone = context.loaded['phone'] as Awaited<ReturnType<typeof createSettingsPhone>>
    phone.core.link.scanByNewDevice()
    const body = within(document.body)
    await waitFor(() => expect(body.getByRole('button', { name: 'Link device' })).toBeVisible(), { timeout: 3000 })
  },
}

/** Use existing opens the camera; one that is not allowed says so, with Try again beside Back. */
export const AccountScanFailed: Story = {
  args: {
    setup: {
      hasIdentity: false,
      camera: () => Promise.reject(new DOMException('Permission denied', 'NotAllowedError')),
    },
    start: ['account'],
  },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Use existing/ }))
    await expect(await canvas.findByText('The camera is not allowed.')).toBeVisible()
  },
}

/** The theme, dark mode and tab transition. */
export const Appearance: Story = { args: { start: ['appearance'] } }

/** The themes, each with a swatch, and a field that finds one. */
export const Theme: Story = { args: { start: ['appearance', 'theme'] } }

/** A tap on the tab transition opens its sheet; a choice applies and closes it. */
export const AppearanceTabTransition: Story = {
  args: { start: ['appearance'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Tab transition/ }))
    const sheet = within(document.body)
    await waitFor(() => expect(sheet.getByRole('button', { name: 'Simple' })).toBeVisible())
    await userEvent.click(sheet.getByRole('button', { name: 'Standard' }))
    await waitFor(() => expect(canvas.getByRole('button', { name: /Tab transition/ })).toHaveTextContent('Standard'))
  },
}

/** Every vault of this phone with how it syncs, the synced vaults not on it, and New vault at the foot. */
export const Sync: Story = { args: { start: ['sync'] } }

/** A tap on a vault in the cloud asks to get it onto this phone. */
export const SyncCloudVault: Story = {
  args: { start: ['sync'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Work/ }))
    const turnOn = await within(document.body).findByRole('button', { name: 'Turn on sync' })
    await waitFor(() => expect(turnOn).toBeVisible())
  },
}

/** New vault asks for the name of the vault, then makes it on this phone and syncs it. */
export const SyncNewVault: Story = {
  args: { start: ['sync'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'New vault' }))
    const name = await within(document.body).findByRole('textbox', { name: 'Vault' })
    await userEvent.clear(name)
    await userEvent.type(name, 'Seeds')
    await userEvent.click(within(document.body).getByRole('button', { name: 'Create' }))
    await expect(await canvas.findByRole('button', { name: /Seeds/ })).toBeVisible()
  },
}

export const Plex: Story = { args: { start: ['plex'] } }

/** Line thickness draws the plex in small above its options; a choice redraws it, Done keeps it. */
export const PlexLineThickness: Story = {
  args: { start: ['plex'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Line thickness/ }))
    await userEvent.click(await within(document.body).findByRole('button', { name: 'Heavy' }))
    await waitFor(() => expect(within(document.body).getByRole('button', { name: 'Done' })).toBeVisible())
  },
}

/** The sync interval as a list of a few lengths; a choice is written and shown in the row. */
export const SyncInterval: Story = {
  args: { start: ['sync'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Sync interval/ }))
    const sheet = within(document.body)
    await waitFor(() => expect(sheet.getByRole('button', { name: '30 seconds' })).toBeVisible())
    await userEvent.click(sheet.getByRole('button', { name: '5 minutes' }))
    await waitFor(() => expect(canvas.getByRole('button', { name: /Sync interval/ })).toHaveTextContent('5 minutes'))
  },
}

/** Semantic search, the stored vectors and the two settings of the index. */
export const Search: Story = { args: { start: ['search'] } }

/** How Numen Agent answers. */
export const NumenAgent: Story = { args: { start: ['agent'] } }

/** The language of the dictation, with a field that finds one. */
export const Dictation: Story = { args: { start: ['dictation'] } }

