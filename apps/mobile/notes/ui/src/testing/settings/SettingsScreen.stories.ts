/**
 * The settings of the phone over a phone held in memory: the identity, the vault of the phone and the synced vaults,
 * the subscription, semantic search and the settings the plugins declare. Every screen is a story, and a tap moves
 * between them as on the phone.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { SettingsScreen } from '@/pages/settings'
import { createSettingsPhone, createSubscription, type PhoneSetup } from './phone'

/** What a story sets: the phone it starts with and the pages open over the first one. */
interface SettingsKnobs {
  setup: PhoneSetup
  start: readonly string[]
  onClose: () => void
}

const meta: Meta<SettingsKnobs> = {
  title: 'Phone/Settings',
  component: SettingsScreen,
  parameters: { layout: 'fullscreen' },
  args: { setup: {}, start: [], onClose: fn() },
  loaders: [async ({ args }) => ({ phone: await createSettingsPhone(args.setup) })],
  render: (args, { loaded }) => ({
    components: { SettingsScreen },
    setup: () => ({ args, phone: loaded['phone'] as Awaited<ReturnType<typeof createSettingsPhone>> }),
    template: `
      <div style="block-size: 100dvh">
        <SettingsScreen :apis="phone.apis" :start="args.start" @close="args.onClose" />
      </div>
    `,
  }),
}
export default meta
type Story = StoryObj<SettingsKnobs>

const getCanvas = (canvasElement: HTMLElement) => within(canvasElement)

/** The first page: the identity and the subscription, then the other sections, each with its current value. */
export const Root: Story = {}

/** Back on the first page closes the settings. */
export const ClosesWithBack: Story = {
  tags: ['!dev'],
  play: async ({ canvasElement, args }) => {
    await userEvent.click(await getCanvas(canvasElement).findByRole('button', { name: 'Back' }))
    await expect(args.onClose).toHaveBeenCalledOnce()
  },
}

/** What does not work, stacked above the sections: the backup of the identity and a failed payment. */
export const RootWithProblems: Story = {
  args: { setup: { isBackedUp: false, subscription: createSubscription('grace') } },
}

/** No identity: what Numen Sync needs, and the pages that create it or restore it. */
export const AccountNone: Story = { args: { setup: { hasIdentity: false }, start: ['account'] } }

/** An identity whose recovery words were checked. */
export const Account: Story = { args: { start: ['account'] } }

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
export const AccountScanRefused: Story = {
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

/** The theme and the tab transition. */
export const Appearance: Story = { args: { start: ['appearance'] } }

/** The themes, each with a swatch, and a field that finds one. */
export const Theme: Story = { args: { start: ['appearance', 'theme'] } }

/** A tap on the tab transition opens its sheet; a choice applies and closes it. */
export const AppearanceTabTransition: Story = {
  args: { start: ['appearance'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Tab transition/ }))
    await userEvent.click(await within(document.body).findByRole('button', { name: 'Simple' }))
    await waitFor(() => expect(canvas.getByRole('button', { name: /Tab transition/ })).toHaveTextContent('Simple'))
  },
}

/** Every vault of this phone with how it syncs, the synced vaults not on it, and New vault at the foot. */
export const Sync: Story = { args: { start: ['sync'] } }

/** A tap on a vault in the cloud asks to get it onto this phone. */
export const SyncCloudVault: Story = {
  args: { start: ['sync'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Reading/ }))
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

/** The settings of the plex. */
export const Plex: Story = { args: { start: ['plex'] } }

/** The sync interval as a list of a few lengths; a choice is written and shown in the row. */
export const SyncInterval: Story = {
  args: { start: ['sync'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Sync interval/ }))
    await userEvent.click(await within(document.body).findByRole('button', { name: '5 minutes' }))
    await waitFor(() => expect(canvas.getByRole('button', { name: /Sync interval/ })).toHaveTextContent('5 minutes'))
  },
}

/** Semantic search, the stored vectors and the two settings of the index. */
export const Search: Story = { args: { start: ['search'] } }

/** How Numen Agent answers. */
export const NumenAgent: Story = { args: { start: ['agent'] } }

/** The language of the dictation, with a field that finds one. */
export const Dictation: Story = { args: { start: ['dictation'] } }

/** A subscription: its plan, the date it renews, the space used, and what can be done with it. */
export const Subscription: Story = { args: { start: ['subscription'] } }

/** No subscription: what Numen Sync gives, Monthly and Yearly, and the plans with their prices. */
export const SubscriptionNone: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription'] },
}

/** Yearly shows the prices of a year in place of those of a month. */
export const SubscriptionYearly: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await expect(await canvas.findByText('$5 / month')).toBeVisible()
    await userEvent.click(canvas.getByRole('radio', { name: /Yearly/ }))
    await expect(await canvas.findByText('$48 / year')).toBeVisible()
    await expect(canvas.queryByText('$5 / month')).toBeNull()
  },
}

/** A plan chosen: the sheet says the price and that it renews by itself; no payment is connected yet. */
export const SubscriptionChoose: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /100 GB/ }))
    const subscribe = await within(document.body).findByRole('button', { name: 'Subscribe' })
    await waitFor(() => expect(subscribe).toBeVisible())
  },
}

/** Another plan of a subscription: the current one is marked, and a switch asks first. */
export const SubscriptionChangePlan: Story = { args: { start: ['subscription', 'plans'] } }

/** Cancel subscription asks first, in the alarm colour. */
export const SubscriptionCancel: Story = {
  args: { start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Cancel subscription/ }))
    const keep = await within(document.body).findByRole('button', { name: 'Keep subscription' })
    await waitFor(() => expect(keep).toBeVisible())
  },
}

/** Cancelled: it stays active until its date and does not renew. */
export const SubscriptionCancelled: Story = {
  args: { setup: { subscription: createSubscription('active', true) }, start: ['subscription'] },
}

/** A failed payment heads the page, with the row that updates the payment method. */
export const SubscriptionPaymentFailed: Story = {
  args: { setup: { subscription: createSubscription('grace') }, start: ['subscription'] },
}

/** Expired: the vaults in the cloud can only be read, and the plans are offered again. */
export const SubscriptionExpired: Story = {
  args: { setup: { subscription: createSubscription('readOnly') }, start: ['subscription'] },
}
