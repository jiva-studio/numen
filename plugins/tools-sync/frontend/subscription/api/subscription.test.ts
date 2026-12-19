/**
 * The subscription method of the service as Numen Sync calls it: the fixture of testdata/api is the JSON the Go
 * message encodes to.
 */
import { describe, expect, it } from 'vitest'
import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createSubscriptionClient } from './subscription'

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const ORIGIN = 'http://window'

const createClient = (respond: () => Response) =>
  createSubscriptionClient(
    createApi(SERVICE, { origin: ORIGIN, fetch: () => Promise.resolve(respond()) }),
  )

describe('the subscription client of Numen Sync', () => {
  it('answers the phase of the GetSubscription fixture', async () => {
    const client = createClient(() =>
      Response.json(fixtures['../../../testdata/api/GetSubscription.response.json']),
    )

    const subscription = await client.getSubscription()

    expect([subscription.hasIdentity, subscription.isSyncChosen, subscription.phase]).toStrictEqual(
      [true, true, 'grace'],
    )
  })

  it('answers no identity without an error when the host refuses for want of one', async () => {
    const client = createClient(() =>
      Response.json({ code: 'requirement_unmet', message: 'needs identity' }, { status: 503 }),
    )

    expect(await client.getSubscription()).toStrictEqual({
      hasIdentity: false,
      isSyncChosen: false,
      phase: '',
    })
  })

  it('answers an identity that has not chosen Numen Sync while nothing started the backend', async () => {
    const client = createClient(() =>
      Response.json({ code: 'not_started', message: 'not running' }, { status: 503 }),
    )

    expect(await client.getSubscription()).toStrictEqual({
      hasIdentity: true,
      isSyncChosen: false,
      phase: '',
    })
  })
})
