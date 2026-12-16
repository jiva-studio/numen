/**
 * What the page asks for and draws, held against the policy it carries. The policy itself and the
 * hosts the sources may name are pinned by the check `ts/window-sources`. Nothing here runs on a
 * phone: what a WebView makes of the policy is answered by a device and by nothing else.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createNoteApi } from '@/entities/note'
import { createMobileClients, startCore } from '@/shared/api/clients'
import App from './App.vue'

vi.mock('@capacitor/core', () => ({
  registerPlugin: () => ({ start: async () => ({ port: 45123, dir: '/data', token: 't0ken', syncService: 'test.sync.service' }) }),
}))

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
  document.body.innerHTML = ''
})

describe('App network policy', () => {
  it('reaches the core on the loopback address and nowhere else', async () => {
    const request: string[] = []
    vi.stubGlobal('fetch', async (input: unknown) => {
      request.push(input instanceof Request ? input.url : String(input))
      throw new Error('this test serves nothing')
    })

    const { transport } = await startCore()
    const notes = createNoteApi(createMobileClients(transport).notes)
    await expect(notes.readNote('Physics.md')).rejects.toThrow()

    expect(request).not.toStrictEqual([])
    for (const address of request) expect(new URL(address).origin).toBe('http://127.0.0.1:45123')
  })
})

describe('App note image rendering policy', () => {
  it('keeps markdown image links as plain text without creating img elements', async () => {
    const answers: Record<string, object> = {
      GetOpeningNote: { note: { path: 'Synced.md' } },
      ReadNote: { body: 'A note synced from elsewhere.\n\n![](https://evil.example/pixel.png)\n' },
    }
    vi.stubGlobal('fetch', async (input: RequestInfo | URL) => {
      const method =
        String(input instanceof Request ? input.url : input)
          .split('/')
          .pop() ?? ''
      return new Response(JSON.stringify(answers[method] ?? {}), {
        headers: { 'content-type': 'application/json' },
      })
    })

    const sheet = mount(App, { attachTo: document.body })
    await flushPromises()
    expect(document.querySelector('textarea')?.value).toContain('https://evil.example/pixel.png')
    expect(document.querySelectorAll('img[src]')).toHaveLength(0)

    sheet.unmount()
  })
})
