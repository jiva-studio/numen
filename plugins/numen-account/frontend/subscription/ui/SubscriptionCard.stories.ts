import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { asValue } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import SubscriptionCard from './SubscriptionCard.vue'
import '../../ui/settings.css'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>

const CHOOSE_PLAN = 'Choose a plan'
const HAVE_KEY = 'I have a key'
const PLUS_LINE = 'Plus, $12 / month, billed monthly'
const NOW = new Date('2026-11-23T12:00:00Z')

const GIB = 2 ** 30
const createPlans = (id: string, name: string, gigabytes: number, cents: readonly number[]) => [
  {
    id,
    name,
    quotaBytes: gigabytes * GIB,
    priceCents: cents[0] ?? 0,
    currency: 'USD',
    period: 'month' as const,
  },
  {
    id: `${id}-yearly`,
    name,
    quotaBytes: gigabytes * GIB,
    priceCents: cents[1] ?? 0,
    currency: 'USD',
    period: 'year' as const,
  },
]
const PLANS = [
  ...createPlans('light', 'Numen Light', 2, [500, 4800]).map((plan) => ({
    ...plan,
    usageMultiple: 1,
  })),
  ...createPlans('plus', 'Numen Plus', 20, [1200, 12000]).map((plan) => ({
    ...plan,
    isRecommended: true,
    usageMultiple: 5,
  })),
  ...createPlans('max', 'Numen Max', 100, [2500, 24000]).map((plan) => ({
    ...plan,
    usageMultiple: 10,
    isChargedNow: true,
  })),
  ...createPlans('ultra', 'Numen Ultra', 250, [5000, 48000]).map((plan) => ({
    ...plan,
    usageMultiple: 20,
    isChargedNow: true,
  })),
]

const createResponse = (patch: Partial<SubscriptionResponse>): SubscriptionResponse => ({
  hasIdentity: true,
  isChosen: true,
  phase: 'none',
  periodEndAt: '',
  writesEndAt: '',
  deleteAt: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
  ...patch,
})

const KEY = 'ABCDE-FGHIJ-KLMNO-PQRST-UVWXY'

const LINKED = createResponse({
  phase: 'active',
  role: 'member',
  actions: ['unlink'],
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'plus',
  quotaBytes: 20 * GIB,
})

const createArgs = (
  answer: () => Promise<SubscriptionResponse>,
  link: SubscriptionClient['linkSubscription'] = () => Promise.resolve({ subscription: LINKED }),
) => ({
  client: {
    getSubscription: answer,
    listPlans: () => Promise.resolve(PLANS),
    changePlan: (plan: string) =>
      Promise.resolve(createResponse({ phase: 'active', plan, quotaBytes: 20 * GIB })),
    createCheckout: () => Promise.resolve('https://pay.example/checkout/abc'),
    linkSubscription: link,
    unlinkSubscription: () => Promise.resolve(createResponse({})),
    resumeSubscription: () => Promise.resolve(createResponse({})),
    createPortalSession: () => Promise.resolve('https://portal.example/session/1'),
  },
  openExternal: () => Promise.resolve(asValue(null)),
  now: () => NOW,
})

const meta = {
  title: 'NumenSync/Subscription',
  component: SubscriptionCard,
  args: createArgs(() => Promise.resolve(createResponse({}))),
} satisfies Meta<typeof SubscriptionCard>

export default meta
type Story = StoryObj<typeof meta>

const openBuyDialog = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await userEvent.click(await canvas.findByRole('button', { name: CHOOSE_PLAN }))
  return within(
    await within(canvasElement.ownerDocument.body).findByRole('dialog', { name: CHOOSE_PLAN }),
  )
}

const openKeyDialog = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await userEvent.click(await canvas.findByRole('button', { name: HAVE_KEY }))
  return within(
    await within(canvasElement.ownerDocument.body).findByRole('dialog', { name: HAVE_KEY }),
  )
}

export const None: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(
      await canvas.findByRole('heading', { name: 'One plan for sync and agent' }),
    ).toBeVisible()
    await expect(await canvas.findByRole('button', { name: CHOOSE_PLAN })).toBeVisible()
    await expect(await canvas.findByRole('button', { name: HAVE_KEY })).toBeVisible()
    await expect(canvas.queryByText('No subscription')).toBeNull()
  },
}

/** The server sells no plans: the start block says so under its link, as an alert. */
export const NoPlans: Story = {
  args: (() => {
    const args = createArgs(() => Promise.resolve(createResponse({})))
    return { ...args, client: { ...args.client, listPlans: () => Promise.resolve([]) } }
  })(),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const heading = await canvas.findByRole('heading', {
      name: 'One plan for sync and agent',
    })
    const alert = await canvas.findByRole('alert')
    await expect(alert).toHaveTextContent('The account server sells no plans.')
    await expect(alert).toBeVisible()
    await expect(heading.parentElement).toContainElement(alert)
    await expect(heading.parentElement).toContainElement(
      canvas.getByRole('button', { name: HAVE_KEY }),
    )
  },
}

export const Active: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'active',
        role: 'owner',
        actions: ['changePlan', 'openBillingPortal'],
        periodEndAt: '2026-12-23T12:00:00Z',
        plan: 'plus',
        quotaBytes: 20 * GIB,
        usedBytes: 2 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('December 23, 2026')).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Change plan' })).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Manage subscription' })).toBeVisible()
  },
}

export const Grace: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'grace',
        role: 'owner',
        actions: ['openBillingPortal'],
        periodEndAt: '2026-11-20T12:00:00Z',
        writesEndAt: '2026-11-27T12:00:00Z',
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(/^The payment did not go through\./)).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Update payment method' })).toBeVisible()
  },
}

export const ReadOnly: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'readOnly',
        periodEndAt: '2026-11-13T12:00:00Z',
        writesEndAt: '2026-11-13T12:00:00Z',
        deleteAt: '2027-01-12T12:00:00Z',
        plan: 'plus',
        quotaBytes: 20 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(
      await canvas.findByText(
        'Changes stay on this device. The cloud deletes your synced vaults on January 12, 2027.',
      ),
    ).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Renew Plus monthly' })).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Choose another plan' })).toBeVisible()
    await expect(await canvas.findByRole('button', { name: HAVE_KEY })).toBeVisible()
  },
}

export const Deleted: Story = {
  args: createArgs(() => Promise.resolve(createResponse({ phase: 'deleted' }))),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(
      await canvas.findByText('The cloud deleted your vaults. Buy a subscription to sync again.'),
    ).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Choose another plan' })).toBeVisible()
  },
}

export const NoIdentity: Story = {
  args: createArgs(() => Promise.resolve(createResponse({ hasIdentity: false, phase: '' }))),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(
      await canvas.findByText(
        'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them.',
      ),
    ).toBeVisible()
    await expect(canvas.getByText('No identity on this device')).toBeVisible()
  },
}

export const Unreachable: Story = {
  args: {
    ...createArgs(() =>
      Promise.reject(
        Object.assign(new Error('Could not reach the account server'), { code: 'unavailable' }),
      ),
    ),
    settings: {
      get: <T>() => 'https://sync.numen.md' as T,
      onChange: () => ({ dispose: () => undefined }),
    },
    openSettings: () => undefined,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('The account server is not available.')).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Open the settings' })).toBeVisible()
  },
}

export const OffersEveryPlan: Story = {
  play: async ({ canvasElement }) => {
    const dialog = await openBuyDialog(canvasElement)
    await expect(dialog.getByRole('radio', { name: 'Light' })).toHaveTextContent('$5')
    await expect(dialog.getByRole('radio', { name: 'Plus' })).toBeChecked()
    await expect(dialog.getByRole('radio', { name: 'Max' })).toHaveTextContent('$25')
    await expect(dialog.getByRole('radio', { name: 'Monthly' })).toBeChecked()
    await expect(dialog.getByText('Save up to 20%')).toBeVisible()
    await expect(dialog.getByText('Plus, $12 / month')).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Subscribe' })).toBeEnabled()
  },
}

export const OffersYearlyPlans: Story = {
  play: async ({ canvasElement }) => {
    const dialog = await openBuyDialog(canvasElement)
    await userEvent.click(dialog.getByRole('radio', { name: /^Yearly/ }))
    await expect(dialog.getByRole('radio', { name: /^Yearly/ })).toBeChecked()
    await expect(dialog.getByRole('radio', { name: 'Light' })).toHaveTextContent(
      'billed $48 yearly',
    )
    await userEvent.click(dialog.getByRole('radio', { name: 'Max' }))
    await expect(dialog.getByRole('radio', { name: 'Max' })).toBeChecked()
    await expect(dialog.getByText('Max, $20 / month, billed $240 yearly')).toBeVisible()
  },
}

const AWAY_SERVER = { isAway: false, bought: [] as string[] }

export const PickKeptWhileServerAway: Story = {
  args: (() => {
    const args = createArgs(() =>
      AWAY_SERVER.isAway
        ? Promise.reject(
            Object.assign(new Error('Could not reach the account server'), { code: 'unavailable' }),
          )
        : Promise.resolve(createResponse({})),
    )
    return {
      ...args,
      client: {
        ...args.client,
        createCheckout: (plan: string) => {
          AWAY_SERVER.bought.push(plan)
          return Promise.resolve('https://pay.example/checkout/abc')
        },
      },
      refreshMs: { noIdentity: 50, ready: 50, unreachable: 50 },
    }
  })(),
  play: async ({ canvasElement }) => {
    AWAY_SERVER.isAway = false
    AWAY_SERVER.bought.length = 0
    const canvas = within(canvasElement)
    const page = within(canvasElement.ownerDocument.body)
    const dialog = await openBuyDialog(canvasElement)
    await userEvent.click(dialog.getByRole('radio', { name: /^Yearly/ }))
    await userEvent.click(dialog.getByRole('radio', { name: 'Light' }))
    AWAY_SERVER.isAway = true
    await expect(await canvas.findByText('The account server is not available.')).toBeVisible()
    AWAY_SERVER.isAway = false
    const tile = await page.findByRole('radio', { name: 'Light' }, { timeout: 3000 })
    await expect(tile).toBeChecked()
    const back = within(tile.closest<HTMLElement>('[role="dialog"]') ?? canvasElement)
    await expect(back.getByRole('radio', { name: /^Yearly/ })).toBeChecked()
    await expect(back.getByText('Light, $4 / month, billed $48 yearly')).toBeVisible()
    await userEvent.click(back.getByRole('button', { name: 'Subscribe' }))
    await expect(AWAY_SERVER.bought).toEqual(['light-yearly'])
  },
}

export const ActiveWithPlanAndUsage: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'active',
        role: 'owner',
        actions: ['changePlan', 'openBillingPortal'],
        periodEndAt: '2026-12-23T12:00:00Z',
        plan: 'plus',
        quotaBytes: 20 * GIB,
        usedBytes: 2 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(PLUS_LINE)).toBeVisible()
    await expect(await canvas.findByText('2 GB of 20 GB')).toBeVisible()
    await expect(await canvas.findByRole('progressbar', { name: 'Space used' })).toBeVisible()
  },
}

const changePlanArgs = createArgs(() =>
  Promise.resolve(
    createResponse({
      phase: 'active',
      role: 'owner',
      actions: ['changePlan', 'openBillingPortal'],
      periodEndAt: '2026-12-23T12:00:00Z',
      plan: 'plus',
      quotaBytes: 20 * GIB,
      usedBytes: 2 * GIB,
    }),
  ),
)

export const ChangePlanOpen: Story = {
  args: changePlanArgs,
  play: async ({ canvasElement }) => {
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Change plan' }))
    const page = within(canvasElement.ownerDocument.body)
    const dialog = within(await page.findByRole('dialog', { name: CHOOSE_PLAN }))
    await expect(dialog.getByRole('radio', { name: 'Plus' })).toBeDisabled()
    await expect(dialog.getByRole('radio', { name: 'Plus' })).toHaveTextContent('Current plan')
    await expect(dialog.getByRole('button', { name: 'Change plan' })).toBeDisabled()
    await userEvent.click(dialog.getByRole('radio', { name: /^Yearly/ }))
    await userEvent.click(dialog.getByRole('radio', { name: 'Plus' }))
    await expect(dialog.getByRole('button', { name: 'Change plan' })).toBeEnabled()
  },
}

export const ChangeYearlyPlanOpen: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'active',
        role: 'owner',
        actions: ['changePlan', 'openBillingPortal'],
        periodEndAt: '2027-11-23T12:00:00Z',
        plan: 'plus-yearly',
        quotaBytes: 20 * GIB,
        usedBytes: 2 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('Plus, $10 / month, billed yearly')).toBeVisible()
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Change plan' }))
    const page = within(canvasElement.ownerDocument.body)
    const dialog = within(await page.findByRole('dialog', { name: CHOOSE_PLAN }))
    await expect(dialog.getByRole('radio', { name: /^Yearly/ })).toBeChecked()
    await expect(dialog.getByRole('radio', { name: 'Plus' })).toBeDisabled()
  },
}

export const ConfirmSwitch: Story = {
  args: changePlanArgs,
  play: async ({ canvasElement }) => {
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Change plan' }))
    const page = within(canvasElement.ownerDocument.body)
    const plans = within(await page.findByRole('dialog', { name: CHOOSE_PLAN }))
    await userEvent.click(plans.getByRole('radio', { name: 'Max' }))
    await userEvent.click(plans.getByRole('button', { name: 'Change plan' }))
    const dialog = await page.findByRole('alertdialog', { name: 'Switch to Max monthly?' })
    await expect(dialog).toHaveTextContent('Plus, $12 / month')
    await expect(dialog).toHaveTextContent('Max, $25 / month')
    await expect(dialog).toHaveTextContent('Charged now')
    await expect(
      within(dialog).getByRole('button', { name: 'Switch to Max monthly' }),
    ).toBeVisible()
    await expect(within(dialog).getByRole('button', { name: 'Cancel' })).toHaveFocus()
  },
}

export const ChangingPlan: Story = {
  args: (() => {
    const args = changePlanArgs
    return {
      ...args,
      client: {
        ...args.client,
        changePlan: () => new Promise<SubscriptionResponse>(() => undefined),
      },
    }
  })(),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await within(canvasElement).findByRole('button', { name: 'Change plan' }))
    const page = within(canvasElement.ownerDocument.body)
    const plans = within(await page.findByRole('dialog', { name: CHOOSE_PLAN }))
    await userEvent.click(plans.getByRole('radio', { name: 'Max' }))
    await userEvent.click(plans.getByRole('button', { name: 'Change plan' }))
    const confirm = await page.findByRole('alertdialog', { name: 'Switch to Max monthly?' })
    await userEvent.click(within(confirm).getByRole('button', { name: 'Switch to Max monthly' }))
    await expect(await canvas.findByRole('status')).toHaveTextContent('Changing the plan…')
  },
}

export const FullPlan: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'active',
        role: 'owner',
        actions: ['changePlan', 'openBillingPortal'],
        periodEndAt: '2026-12-23T12:00:00Z',
        plan: 'light',
        quotaBytes: 2 * GIB,
        usedBytes: 20 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('20 GB of 2 GB')).toBeVisible()
    await expect(
      await canvas.findByText(/^Cloud storage is full: changes stay on this device/),
    ).toBeVisible()
  },
}

export const EndedWithPlan: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'grace',
        role: 'owner',
        actions: ['openBillingPortal'],
        periodEndAt: '2026-11-20T12:00:00Z',
        writesEndAt: '2026-11-27T12:00:00Z',
        plan: 'plus',
        quotaBytes: 20 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(PLUS_LINE)).toBeVisible()
    await expect(await canvas.findByRole('button', { name: 'Update payment method' })).toBeVisible()
  },
}

export const WaitingForPayment: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const dialog = await openBuyDialog(canvasElement)
    await userEvent.click(dialog.getByRole('button', { name: 'Subscribe' }))
    await expect(await canvas.findByRole('status')).toHaveTextContent(
      'Finish the payment in your browser. This card updates by itself.',
    )
    await expect(await canvas.findByRole('button', { name: 'Cancel' })).toBeVisible()
    await expect(
      within(canvasElement.ownerDocument.body).queryByRole('dialog', { name: CHOOSE_PLAN }),
    ).toBeNull()
    const title = canvas.getByText('One plan for sync and agent')
    await expect(title).toBeVisible()
    await expect(title.closest('[inert]')).not.toBeNull()
  },
}

export const CancelWaiting: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const dialog = await openBuyDialog(canvasElement)
    await userEvent.click(dialog.getByRole('button', { name: 'Subscribe' }))
    await userEvent.click(await canvas.findByRole('button', { name: 'Cancel' }))
    await expect(canvas.queryByRole('status')).toBeNull()
    await expect(await canvas.findByRole('button', { name: CHOOSE_PLAN })).toBeVisible()
  },
}

export const BuyAfterEnd: Story = {
  args: createArgs(() =>
    Promise.resolve(
      createResponse({
        phase: 'readOnly',
        periodEndAt: '2026-11-13T12:00:00Z',
        deleteAt: '2027-01-12T12:00:00Z',
        plan: 'plus',
        quotaBytes: 20 * GIB,
      }),
    ),
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'Renew Plus monthly' }))
    await expect(await canvas.findByRole('status')).toHaveTextContent(
      'Finish the payment in your browser. This card updates by itself.',
    )
    const plan = canvas.getByText(/^Plus, \$12 \/ month, billed monthly — ended/)
    await expect(plan).toBeVisible()
    await expect(plan.closest('[inert]')).not.toBeNull()
  },
}

const OPENED: string[] = []

export const LegalDocuments: Story = {
  args: {
    ...createArgs(() =>
      Promise.resolve(
        createResponse({
          phase: 'active',
          role: 'owner',
          actions: ['changePlan', 'openBillingPortal'],
          periodEndAt: '2026-12-23T12:00:00Z',
          plan: 'plus',
          quotaBytes: 20 * GIB,
        }),
      ),
    ),
    openExternal: (url: string) => {
      OPENED.push(url)
      return Promise.resolve(asValue(null))
    },
    legal: [
      { id: 'terms', title: 'Terms', url: 'https://numen.md/sync/terms' },
      { id: 'privacy', title: 'Privacy', url: 'https://numen.md/sync/privacy' },
    ],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText(PLUS_LINE)).toBeVisible()
    await userEvent.click(await canvas.findByRole('button', { name: 'More actions' }))
    const page = within(canvasElement.ownerDocument.body)
    await expect(await page.findByRole('menuitem', { name: 'Terms' })).toBeVisible()
    await userEvent.click(await page.findByRole('menuitem', { name: 'Privacy' }))
    await expect(OPENED).toEqual(['https://numen.md/sync/privacy'])
  },
}

export const KeyEmpty: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key', app: 'docs', width: 640, height: 334 }],
  },
  play: async ({ canvasElement }) => {
    const dialog = await openKeyDialog(canvasElement)
    await expect(dialog.getByLabelText('License key')).toHaveValue('')
    await expect(dialog.getByRole('button', { name: 'Link key' })).toBeDisabled()
  },
}

export const KeyRefused: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key-refused', app: 'docs', width: 640, height: 358 }],
  },
  args: createArgs(
    () => Promise.resolve(createResponse({})),
    () => Promise.resolve({ subscription: createResponse({}), refusal: 'keyUsed' as const }),
  ),
  play: async ({ canvasElement }) => {
    const dialog = await openKeyDialog(canvasElement)
    await userEvent.type(dialog.getByLabelText('License key'), KEY)
    await userEvent.click(dialog.getByRole('button', { name: 'Link key' }))
    await expect(await dialog.findByRole('alert')).toHaveTextContent(
      'This key is already used by another identity.',
    )
    await expect(dialog.getByLabelText('License key')).toHaveValue(KEY)
  },
}

export const KeyLinked: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'sync-key-linked', app: 'docs', width: 640, height: 236 }],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const dialog = await openKeyDialog(canvasElement)
    await userEvent.type(dialog.getByLabelText('License key'), KEY.toLowerCase())
    await userEvent.click(dialog.getByRole('button', { name: 'Link key' }))
    await expect(await canvas.findByText(PLUS_LINE)).toBeVisible()
    await expect(
      within(canvasElement.ownerDocument.body).queryByRole('dialog', { name: HAVE_KEY }),
    ).toBeNull()
    await expect(canvas.queryByRole('button', { name: HAVE_KEY })).toBeNull()
  },
}

export const NoSubscriptionWithoutPurchase: Story = {
  args: { ...createArgs(() => Promise.resolve(createResponse({}))), isPurchaseBlocked: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('This identity has no subscription.')).toBeVisible()
    await expect(canvas.queryByLabelText('I have a key')).toBeNull()
  },
}

const GOOGLE_PLAY = createResponse({
  phase: 'active',
  role: 'owner',
  store: 'googlePlay',
  periodEndAt: '2026-12-23T12:00:00Z',
  plan: 'plus',
  quotaBytes: 20 * GIB,
  usedBytes: 2 * GIB,
})

export const GooglePlay: Story = {
  args: createArgs(() => Promise.resolve(GOOGLE_PLAY)),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('Managed in Google Play')).toBeVisible()
    await expect(await canvas.findByText('December 23, 2026')).toBeVisible()
    await expect(canvas.queryByRole('button', { name: 'Change plan' })).toBeNull()
    await expect(canvas.queryByRole('button', { name: 'Manage subscription' })).toBeNull()
  },
}

export const GooglePlayCanceled: Story = {
  args: createArgs(() => Promise.resolve({ ...GOOGLE_PLAY, isCanceled: true })),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await expect(await canvas.findByText('Won’t renew')).toBeVisible()
    await expect(await canvas.findByText('Managed in Google Play')).toBeVisible()
    await expect(canvas.queryByRole('button', { name: 'Renew' })).toBeNull()
  },
}
