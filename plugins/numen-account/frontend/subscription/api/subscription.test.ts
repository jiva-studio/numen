/**
 * The subscription methods of the service as the settings view calls them: the fixtures of testdata/api are
 * the JSON the Go messages encode to, and a failed call throws an error with the code of the backend.
 */
import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { getFailureCode } from '../../api/failure'
import { createSubscriptionClient } from './subscription'
import type { SubscriptionClient } from './subscription'

type SubscriptionResponse = Awaited<ReturnType<SubscriptionClient['getSubscription']>>
interface CreateCheckoutResponse {
  readonly checkoutUrl: string
}

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const read = (name: string): unknown => fixtures[`../../../testdata/api/${name}.json`]

const ORIGIN = 'http://window'

interface Sent {
  readonly url: string
  readonly body: unknown
}

const createClient = (respond: () => Response) => {
  const sent: Sent[] = []
  const client = createSubscriptionClient(
    createApi(SERVICE, {
      origin: ORIGIN,
      fetch: async (url, init) => {
        sent.push({ url: String(url), body: JSON.parse(String(init?.body)) })
        return respond()
      },
    }),
  )
  return { client, sent }
}

describe('the fixtures of the subscription methods', () => {
  it('reads the GetSubscription fixture as SubscriptionResponse', () => {
    const response: SubscriptionResponse = {
      hasIdentity: true,
      isChosen: true,
      phase: 'grace',
      role: 'owner',
      actions: ['changePlan', 'openBillingPortal'],
      periodEndAt: '2026-11-20T12:00:00Z',
      writesEndAt: '2026-11-27T12:00:00Z',
      deleteAt: '2027-01-19T12:00:00Z',
      plan: 'plus',
      quotaBytes: 107374182400,
      usedBytes: 2147483648,
      store: 'website',
      isPaymentFailed: true,
    }

    expect(read('GetSubscription.request')).toStrictEqual({})
    expect(read('GetSubscription.response')).toStrictEqual(response)
  })

  it('reads the CreateCheckout fixture as CreateCheckoutResponse', () => {
    const response: CreateCheckoutResponse = { checkoutUrl: 'https://pay.example/checkout/abc' }

    expect(read('CreateCheckout.request')).toStrictEqual({
      plan: 'plus',
      requestId: '7d2e9c41-1b3a-4f5e-8c6d-2a9b8e7f6c5d',
    })
    expect(read('CreateCheckout.response')).toStrictEqual(response)
  })

  it('reads the ListPlans fixture as the plans ascending by quota and then by period', () => {
    expect(read('ListPlans.request')).toStrictEqual({})
    expect(read('ListPlans.response')).toStrictEqual({
      plans: [
        {
          id: 'basic',
          name: 'Basic',
          quotaBytes: 10737418240,
          priceCents: 500,
          currency: 'USD',
          period: 'month',
          isChargedNow: false,
        },
        {
          id: 'basic-yearly',
          name: 'Basic',
          quotaBytes: 10737418240,
          priceCents: 4800,
          currency: 'USD',
          period: 'year',
        },
        {
          id: 'plus',
          name: 'Plus',
          quotaBytes: 107374182400,
          priceCents: 1000,
          currency: 'USD',
          period: 'month',
          isRecommended: true,
          usageMultiple: 5,
          storeProducts: [{ store: 'googlePlay', productId: 'plus', basePlanId: 'monthly' }],
        },
        {
          id: 'plus-yearly',
          name: 'Plus',
          quotaBytes: 107374182400,
          priceCents: 9600,
          currency: 'USD',
          period: 'year',
          isRecommended: true,
          usageMultiple: 5,
        },
        {
          id: 'pro',
          name: 'Pro',
          quotaBytes: 268435456000,
          priceCents: 1500,
          currency: 'USD',
          period: 'month',
        },
        {
          id: 'pro-yearly',
          name: 'Pro',
          quotaBytes: 268435456000,
          priceCents: 14400,
          currency: 'USD',
          period: 'year',
          isChargedNow: true,
        },
      ],
    })
  })

  it('reads the LinkSubscription fixture as the key typed and the subscription after the link', () => {
    expect(read('LinkSubscription.request')).toStrictEqual({
      licenseKey: 'ABCDE-FGHIJ-KLMNO-PQRST-UVWXY',
    })
    expect(read('LinkSubscription.response')).toStrictEqual({
      subscription: {
        hasIdentity: true,
        isChosen: true,
        phase: 'active',
        periodEndAt: '2026-12-20T12:00:00Z',
        writesEndAt: '2026-12-27T12:00:00Z',
        deleteAt: '2027-02-18T12:00:00Z',
        plan: 'plus',
        quotaBytes: 107374182400,
        usedBytes: 0,
      },
    })
  })

  it('reads the ChangePlan fixture as the subscription after the change', () => {
    expect(read('ChangePlan.request')).toStrictEqual({
      plan: 'pro',
      requestId: '0b6f3a52-6a0e-4c2d-9a8e-3f1c2d4e5a6b',
    })
    expect(read('ChangePlan.response')).toStrictEqual({
      subscription: {
        hasIdentity: true,
        isChosen: true,
        phase: 'active',
        periodEndAt: '2026-12-20T12:00:00Z',
        writesEndAt: '2026-12-27T12:00:00Z',
        deleteAt: '2027-02-18T12:00:00Z',
        plan: 'pro',
        quotaBytes: 268435456000,
        usedBytes: 1073741824,
      },
    })
  })
})

describe('the subscription client', () => {
  it('answers a device with no identity when the host does not start the backend', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    expect((await client.getSubscription()).hasIdentity).toBe(false)
  })

  it('throws the failure of a backend that did not start', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'not_started', message: 'not running' }, { status: 503 }),
    )

    const failure: unknown = await client.getSubscription().catch((error: unknown) => error)

    expect(getFailureCode(failure)).toBe('not_started')
  })

  it('asks GetSubscription and answers its response', async () => {
    const answer = read('GetSubscription.response') as SubscriptionResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.getSubscription()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/GetSubscription`, body: {} }])
    expect(response).toStrictEqual(answer)
  })

  it('asks CreateCheckout and answers the address of the payment page', async () => {
    const answer = read('CreateCheckout.response') as CreateCheckoutResponse
    const { client, sent } = createClient(() => Response.json(answer))

    const url = await client.createCheckout('plus', 'buy-plus')

    expect(sent).toStrictEqual([
      {
        url: `${ORIGIN}/${SERVICE}/CreateCheckout`,
        body: { plan: 'plus', requestId: 'buy-plus' },
      },
    ])
    expect(url).toBe('https://pay.example/checkout/abc')
  })

  it('asks ListPlans and answers the plans', async () => {
    const answer = read('ListPlans.response') as { plans: unknown[] }
    const { client, sent } = createClient(() => Response.json(answer))

    const plans = await client.listPlans()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/ListPlans`, body: {} }])
    expect(plans).toStrictEqual(answer.plans)
  })

  it('asks ChangePlan with the plan and answers the subscription after the change', async () => {
    const answer = read('ChangePlan.response') as { subscription: SubscriptionResponse }
    const { client, sent } = createClient(() => Response.json(answer))

    const subscription = await client.changePlan('pro', 'change-to-pro')

    expect(sent).toStrictEqual([
      {
        url: `${ORIGIN}/${SERVICE}/ChangePlan`,
        body: { plan: 'pro', requestId: 'change-to-pro' },
      },
    ])
    expect(subscription).toStrictEqual(answer.subscription)
  })

  it('unlinks the key and returns the new subscription', async () => {
    const answer = read('UnlinkSubscription.response') as { subscription: SubscriptionResponse }
    const { client, sent } = createClient(() => Response.json(answer))
    expect(await client.unlinkSubscription('leave-the-family')).toStrictEqual(answer.subscription)
    expect(sent).toStrictEqual([
      {
        url: `${ORIGIN}/${SERVICE}/UnlinkSubscription`,
        body: { requestId: 'leave-the-family' },
      },
    ])
  })

  it('asks LinkSubscription with the key and answers the subscription after the link', async () => {
    const answer = read('LinkSubscription.response') as { subscription: SubscriptionResponse }
    const { client, sent } = createClient(() => Response.json(answer))

    const response = await client.linkSubscription('ABCDE-FGHIJ-KLMNO-PQRST-UVWXY')

    expect(sent).toStrictEqual([
      {
        url: `${ORIGIN}/${SERVICE}/LinkSubscription`,
        body: { licenseKey: 'ABCDE-FGHIJ-KLMNO-PQRST-UVWXY' },
      },
    ])
    expect(response).toStrictEqual(answer)
  })

  it('answers the refusal of LinkSubscription with its reason and the wait', async () => {
    const { client } = createClient(() =>
      Response.json({
        subscription: read('GetSubscription.response'),
        refusal: 'tooManyAttempts',
        retryAfterSeconds: 600,
      }),
    )

    const response = await client.linkSubscription('ABCDE')

    expect(response.refusal).toBe('tooManyAttempts')
    expect(response.retryAfterSeconds).toBe(600)
  })

  it('throws the sentence of the key a failed call answers', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'already_exists', message: 'error.samePlan' }, { status: 409 }),
    )

    const answer = client.changePlan('plus', 'change-plus')

    await expect(answer).rejects.toMatchObject({
      message: 'The account has this plan already.',
      code: 'already_exists',
    })
  })

  it('throws the code of a failed call and a text for a message that is no key', async () => {
    const { client } = createClient(() =>
      Response.json(
        { code: 'already_exists', message: 'the account has an active subscription' },
        { status: 409 },
      ),
    )

    const answer = client.createCheckout('plus', 'buy-plus')

    await expect(answer).rejects.toMatchObject({
      message: 'internal error',
      code: 'already_exists',
    })
  })

  it('asks CreatePortalSession and answers the portal address', async () => {
    const { client, sent } = createClient(() =>
      Response.json({ portalUrl: 'https://pay.example/portal/abc' }),
    )

    const url = await client.createPortalSession()

    expect(sent).toStrictEqual([{ url: `${ORIGIN}/${SERVICE}/CreatePortalSession`, body: {} }])
    expect(url).toBe('https://pay.example/portal/abc')
  })

  it('throws requirement_unmet on calls without an identity fallback', async () => {
    const { client } = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    await expect(client.listPlans()).rejects.toMatchObject({ code: 'requirement_unmet' })
  })
})

describe('getFailureCode', () => {
  it('returns the code of an Error carrying a code property', () => {
    const failure = Object.assign(new Error('boom'), { code: 'already_exists' })

    expect(getFailureCode(failure)).toBe('already_exists')
  })

  it('returns empty string for plain errors and non-errors', () => {
    expect(getFailureCode(new Error('plain'))).toBe('')
    expect(getFailureCode({ code: 'already_exists' })).toBe('')
    expect(getFailureCode('nope')).toBe('')
  })
})
