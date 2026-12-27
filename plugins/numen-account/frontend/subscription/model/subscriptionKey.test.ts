import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import type { SubscriptionClient } from '../api/subscription'
import { createClient, createFailure, mountSubscription } from '../testing/subscriptionModel'
import { createResponse } from '../testing/subscriptionCard'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useSubscription license key', () => {
  it('sends the key without spaces and dashes in upper case and takes the subscription the server answers', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link(' abcde-fghij klmno-pqrst-uvwxy ')

    expect(outcome).toStrictEqual(asValue(null))
    expect(client.linkSubscription).toHaveBeenCalledExactlyOnceWith('ABCDEFGHIJKLMNOPQRSTUVWXY')
    expect(subscription.session.account.phase.value).toBe('active')
    expect(subscription.summary.planLine.value).toBe('Light, $10 / month, billed monthly')
  })

  it('asks the server nothing for a key with no characters', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link(' - ')

    expect(outcome).toMatchObject({ ok: false, error: { error: 'emptyKey' } })
    expect(client.linkSubscription).not.toHaveBeenCalled()
  })

  it.each([
    'noSuchKey',
    'keyUsed',
    'alreadySubscribed',
    'paymentReversed',
    'billingUnavailable',
  ] as const)('returns the refusal %s and keeps the account as it was', async (refusal) => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockResolvedValue({ subscription: createResponse(), refusal })
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toMatchObject({ ok: false, error: { error: refusal } })
    expect(subscription.session.account.phase.value).toBe('none')
  })

  it('returns the wait of too many attempts', async () => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockResolvedValue({
      subscription: createResponse(),
      refusal: 'tooManyAttempts',
      retryAfterSeconds: 600,
    })
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toStrictEqual(
      asFailure({
        error: 'tooManyAttempts',
        message:
          'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@numen.md with the Paddle transaction ID or the email address used at checkout.',
      }),
    )
  })

  it('names a wait of weeks in days and gives no time when the server sent none', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    const none = createResponse()
    const submit = async (retryAfterSeconds: number) => {
      client.linkSubscription.mockResolvedValueOnce({
        subscription: none,
        refusal: 'tooManyAttempts',
        retryAfterSeconds,
      })
      subscription.session.key.typed.value = 'ABCDE'
      await subscription.session.key.submit()
      return subscription.session.key.problem.value
    }

    expect(await submit(29 * 86_400 + 3600)).toContain(
      'The key cannot be linked now. Try again in 30 days. To ask us',
    )
    expect(await submit(0)).toContain('The key cannot be linked now. To ask us')
  })

  it('returns the message of a failed call', async () => {
    const client = createClient([createResponse()])
    client.linkSubscription.mockRejectedValue(
      createFailure('unavailable', 'Could not reach the account server'),
    )
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()

    const outcome = await subscription.session.key.link('ABCDE')

    expect(outcome).toStrictEqual(
      asFailure({ error: 'failed', message: 'Could not reach the account server' }),
    )
  })
})

describe('useSubscription license key text', () => {
  it('names each reason in words after the key is submitted', async () => {
    const client = createClient([createResponse()])
    const { subscription } = mountSubscription(client)
    await subscription.session.actions.load()
    const submit = async (answer: Awaited<ReturnType<SubscriptionClient['linkSubscription']>>) => {
      client.linkSubscription.mockResolvedValueOnce(answer)
      subscription.session.key.typed.value = 'ABCDE'
      await subscription.session.key.submit()
      return subscription.session.key.problem.value
    }
    const none = createResponse()

    expect(await submit({ subscription: none, refusal: 'keyUsed' })).toBe(
      'This key is already used by another identity.',
    )
    expect(
      await submit({ subscription: none, refusal: 'tooManyAttempts', retryAfterSeconds: 600 }),
    ).toBe(
      'The key cannot be linked now. Try again in 10 minutes. To ask us to clear the limit, write to support@numen.md with the Paddle transaction ID or the email address used at checkout.',
    )
    expect(await submit({ subscription: none, refusal: 'noSuchKey' })).toBe(
      'No subscription has this key. Check the key. If it is right, write to support@numen.md.',
    )
    client.linkSubscription.mockRejectedValueOnce(createFailure('unavailable', 'down'))
    subscription.session.key.typed.value = 'ABCDE'
    await subscription.session.key.submit()
    expect(subscription.session.key.problem.value).toBe('down')
  })
})
