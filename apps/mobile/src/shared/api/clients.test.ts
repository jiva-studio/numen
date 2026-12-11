/**
 * Where the phone connects to the core: the plugin that starts it, and the address each client
 * uses.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMobileClients, startCore } from './clients'

const PORT = 41234

const plugin = vi.hoisted(() => ({
  start: vi.fn(async () => ({ port: 41234, dir: '/data/vault', token: 't0ken' })),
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
  it('starts NumenCore and binds vault, note, and file clients to its loopback port with bearer auth', async () => {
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

    await expect(clients.vault.getVaultState({})).rejects.toThrow()
    await expect(clients.notes.getOpeningNote({})).rejects.toThrow()
    await expect(clients.files.listFiles({})).rejects.toThrow()
    expect(request).toEqual([
      `http://127.0.0.1:${PORT}/numen.v1.VaultService/GetVaultState`,
      `http://127.0.0.1:${PORT}/numen.v1.NoteService/GetOpeningNote`,
      `http://127.0.0.1:${PORT}/numen.v1.FileService/ListFiles`,
    ])
    expect(authorized).toEqual(['Bearer t0ken', 'Bearer t0ken', 'Bearer t0ken'])
  })
})
