/**
 * The page in a desktop browser under `npm run dev`: Capacitor has no native NumenCore there, and the clients reach
 * the core the dev command started.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMobileClients, startCore } from './clients'

const DEV_CORE = {
  port: 41234,
  token: 't0ken',
  dir: '/home/dev/.cache/numen/mobile-dev',
  syncService: 'test.sync.service',
  accountService: 'test.account.service',
  computeService: 'test.compute.service',
  chatHistoryService: 'test.chat-history.service',
  termsUrl: 'https://example.com/terms',
  privacyUrl: 'https://example.com/privacy',
  computePrivacyUrl: 'https://example.com/compute/privacy',
  subscriptionsUrl: 'https://example.com/subscriptions',
  appVersion: 'dev',
}

afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('startCore in a desktop browser', () => {
  it('sends the calls of the page to the dev core with its token', async () => {
    vi.stubEnv('VITE_NUMEN_DEV_CORE', JSON.stringify(DEV_CORE))
    const request: string[] = []
    const authorized: (string | null)[] = []
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      request.push(input instanceof Request ? input.url : String(input))
      authorized.push(new Headers(init?.headers).get('Authorization'))
      return new Response('{}', { headers: { 'content-type': 'application/json' } })
    })

    const {
      port,
      dir,
      transport,
      plugins,
      syncService,
      accountService,
      computeService,
      chatHistoryService,
      legal,
      subscriptionsUrl,
      appVersion,
    } = await startCore()
    await createMobileClients(transport).identity.getIdentity({})
    await plugins.call(syncService, 'ListRemoteVaults', {})

    expect({
      port,
      dir,
      syncService,
      accountService,
      computeService,
      chatHistoryService,
      legal,
      subscriptionsUrl,
      appVersion,
    }).toStrictEqual({
      port: DEV_CORE.port,
      dir: DEV_CORE.dir,
      syncService: DEV_CORE.syncService,
      accountService: DEV_CORE.accountService,
      computeService: DEV_CORE.computeService,
      chatHistoryService: DEV_CORE.chatHistoryService,
      legal: {
        terms: DEV_CORE.termsUrl,
        privacy: DEV_CORE.privacyUrl,
        computePrivacy: DEV_CORE.computePrivacyUrl,
      },
      subscriptionsUrl: DEV_CORE.subscriptionsUrl,
      appVersion: DEV_CORE.appVersion,
    })
    expect(request).toEqual([
      `http://127.0.0.1:${DEV_CORE.port}/numen.v1.IdentityService/GetIdentity`,
      `http://127.0.0.1:${DEV_CORE.port}/${DEV_CORE.syncService}/ListRemoteVaults`,
    ])
    expect(authorized).toEqual(['Bearer t0ken', 'Bearer t0ken'])
  })
})
