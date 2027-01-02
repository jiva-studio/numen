/**
 * Where the phone connects to the core: the plugin that starts it, and the address each client
 * uses.
 */
import { afterEach, describe, expect, expectTypeOf, it, vi } from 'vitest'
import { createMobileClients, hasCoreMoved, startCore, type MobileClients } from './clients'

const PORT = 41234

const plugin = vi.hoisted(() => ({
  start: vi.fn(async () => ({
    port: 41234,
    dir: '/data/vault',
    token: 't0ken',
    syncService: 'test.sync.service',
    accountService: 'test.account.service',
    computeService: 'test.compute.service',
    chatHistoryService: 'test.chat-history.service',
    termsUrl: 'https://example.com/terms',
    privacyUrl: 'https://example.com/privacy',
    computePrivacyUrl: 'https://example.com/compute/privacy',
    subscriptionsUrl: 'https://example.com/subscriptions',
    appVersion: '1.4.0',
  })),
}))

vi.mock('@capacitor/core', () => ({
  registerPlugin: (name: string) =>
    name === 'NumenCore'
      ? plugin
      : { start: async () => Promise.reject(new Error(`no plugin named ${name}`)) },
}))

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('startCore and createMobileClients', () => {
  it('starts NumenCore and binds note and file clients to its loopback port with bearer auth', async () => {
    const request: string[] = []
    const authorized: (string | null)[] = []
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      request.push(input instanceof Request ? input.url : String(input))
      authorized.push(new Headers(init?.headers).get('Authorization'))
      throw new Error('stubbed transport error')
    })

    const { port, dir, transport } = await startCore()
    const clients = createMobileClients(transport)
    expect(port).toBe(PORT)
    expect(dir).toBe('/data/vault')

    await expect(clients.notes.getOpeningNote({})).rejects.toThrow()
    await expect(clients.files.listFiles({})).rejects.toThrow()
    expect(request).toEqual([
      `http://127.0.0.1:${PORT}/numen.v1.NoteService/GetOpeningNote`,
      `http://127.0.0.1:${PORT}/numen.v1.FileService/ListFiles`,
    ])
    expect(authorized).toEqual(['Bearer t0ken', 'Bearer t0ken'])
  })
})

describe('MobileClients', () => {
  it('has the calls the core serves to the page and no other', () => {
    expectTypeOf<MobileClients['notes']>().toHaveProperty('readNote')
    expectTypeOf<MobileClients['notes']>().not.toHaveProperty('renameNote')
  })
})

describe('startCore and the identity and plugin calls of the page', () => {
  it('binds the identity client to the loopback port of the core with bearer auth', async () => {
    const request: string[] = []
    const authorized: (string | null)[] = []
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      request.push(input instanceof Request ? input.url : String(input))
      authorized.push(new Headers(init?.headers).get('Authorization'))
      return new Response('{}', { headers: { 'content-type': 'application/json' } })
    })

    const { transport } = await startCore()
    await createMobileClients(transport).identity.getIdentity({})

    expect(request).toEqual([`http://127.0.0.1:${PORT}/numen.v1.IdentityService/GetIdentity`])
    expect(authorized).toEqual(['Bearer t0ken'])
  })

  it('sends the calls of the Sync service the core named at start with the token of this start', async () => {
    const request: string[] = []
    const authorized: (string | null)[] = []
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      request.push(input instanceof Request ? input.url : String(input))
      authorized.push(new Headers(init?.headers).get('Authorization'))
      return new Response('{"vaults":[]}', { headers: { 'content-type': 'application/json' } })
    })

    const { plugins, syncService, chatHistoryService } = await startCore()
    expect(chatHistoryService).toBe('test.chat-history.service')
    const answer = await plugins.call(syncService, 'ListRemoteVaults', {})

    expect(syncService).toBe('test.sync.service')
    expect(answer).toStrictEqual({ ok: true, value: { vaults: [] } })
    expect(request).toEqual([`http://127.0.0.1:${PORT}/test.sync.service/ListRemoteVaults`])
    expect(authorized).toEqual(['Bearer t0ken'])
  })
})

describe('hasCoreMoved', () => {
  it.each([
    ['false for the same port and token', {}, false],
    ['true for another port', { port: PORT + 1 }, true],
    ['true for another token', { token: 'n3w-t0ken' }, true],
  ])('returns %s', async (_name, change, expected) => {
    const wire = { origin: `http://127.0.0.1:${PORT}`, token: 't0ken' }
    plugin.start.mockResolvedValueOnce({ ...(await plugin.start()), ...change })

    expect(await hasCoreMoved(wire)).toBe(expected)
  })
})
