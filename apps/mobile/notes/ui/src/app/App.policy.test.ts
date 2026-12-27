/**
 * What the page asks for and draws, held against the policy it carries. The policy itself and the
 * hosts the sources may name are pinned by the check `ts/window-sources`. Nothing here runs on a
 * phone: what a WebView makes of the policy is answered by a device and by nothing else.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import type * as Capacitor from '@capacitor/core'
import { flushPromises, mount } from '@vue/test-utils'
import { createNoteApi } from '@/entities/note'
import { createMobileClients, startCore } from '@/shared/api/clients'
import { NOTES_PLUGIN } from '@/testing/home/fixtures/pluginFiles'
import { getTextElement, readDrawnText } from '@/testing/noteEditor'
import App from './App.vue'
import type * as StartPhonePlugins from './plugins/startPhonePlugins'

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => ({
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    setDarkMode: async () => undefined,
    start: async () => ({
      port: 45123,
      dir: '/data',
      token: 't0ken',
      syncService: 'test.sync.service',
      accountService: 'test.account.service',
      computeService: 'test.compute.service',
      chatHistoryService: 'test.chat-history.service',
    }),
  }),
}))

// The bundler of the test serves the files of the plugins, which the page package serves on a phone.
vi.mock('./plugins/startPhonePlugins', async (importOriginal) => {
  const { startPhonePlugins } = await importOriginal<typeof StartPhonePlugins>()
  const { PLUGIN_FILES } = await import('@/testing/home/fixtures/pluginFiles')
  return {
    startPhonePlugins: (...[phone, ids]: Parameters<typeof startPhonePlugins>) =>
      startPhonePlugins(phone, ids, PLUGIN_FILES),
  }
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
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

/** Every way a note writes an address, in one note. */
const WRITTEN = [
  'A note synced from elsewhere.',
  '![](https://evil.example/pixel.png)',
  '[press](https://evil.example/marked)',
  '<https://evil.example/angled>',
  'https://evil.example/bare',
  '<a href="https://evil.example/raw">raw</a>',
  '<img src="https://evil.example/pixel.png">',
].join('\n\n')

describe('App note rendering policy', () => {
  it('draws no link or form that reaches an address a note writes', async () => {
    vi.stubEnv('VITE_NUMEN_PLUGINS', JSON.stringify([NOTES_PLUGIN]))
    const answers: Record<string, object> = {
      ListFiles: { entries: [{ path: 'Synced.md', name: 'Synced.md', isNote: true }] },
      ReadNote: { body: WRITTEN },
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

    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await app.get('[data-testid="file-row"][data-path="Synced.md"]').trigger('click')
    await flushPromises()

    await vi.waitFor(() => expect(readDrawnText(app)).toContain('A note synced from elsewhere.'))
    const text = readDrawnText(app)
    expect(text).toContain('https://evil.example/angled')
    expect(text).toContain('https://evil.example/bare')
    expect(text).toContain('<a href="https://evil.example/raw">raw</a>')
    const drawn = [document, getTextElement(app).getRootNode() as Document | ShadowRoot]
    const reaching = drawn.flatMap((root) => [
      ...root.querySelectorAll('a[href], area[href], form[action]'),
    ])
    expect(reaching.map((each) => each.outerHTML)).toStrictEqual([])

    app.unmount()
  })
})
