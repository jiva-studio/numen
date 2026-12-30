/**
 * What Plex shows of a vault with no notes on the phone while Numen Sync downloads it. The whole application runs with
 * the real Plex plugin; the native half and the core behind `fetch` are stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { answerOpenStream } from '@/shared/testing/openStream'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import { createStatusChange, createWireVault, type WireVault } from '@/shared/testing/syncWire'
import { createPhoneCore, STARTED_CORE } from '@/testing/settings/phoneCore'
import App from './App.vue'
import type * as StartPhonePlugins from './plugins/startPhonePlugins'

const phone = vi.hoisted(() => ({
  native: {
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    getOffers: async () => ({ offers: [] }),
    setDarkMode: async () => undefined,
    start: async () => ({}),
  },
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => phone.native,
}))

// The bundler of the test serves the files of the plugins, which the page package serves on a phone.
vi.mock('./plugins/startPhonePlugins', async (importOriginal) => {
  const { startPhonePlugins } = await importOriginal<typeof StartPhonePlugins>()
  const { PLUGIN_FILES } = await import('@/testing/home/fixtures/pluginFiles')
  return {
    startPhonePlugins: (...[host, ids]: Parameters<typeof startPhonePlugins>) =>
      startPhonePlugins(host, ids, PLUGIN_FILES),
  }
})

const NO_NOTES = 'No notes in this vault'
const DOWNLOADING = 'Downloading notes…'
const NOT_DOWNLOADED = 'Vault not downloaded'
const DOWNLOADED = { state: 'connected', lastSyncedAt: '2026-12-30T09:40:00Z' } as const

let app: VueWrapper | undefined

const createJson = (value: object): Response =>
  new Response(JSON.stringify(value), { headers: { 'content-type': 'application/json' } })

const createNote = (path: string) => ({ path, title: path.replace(/\.md$/, '') })

async function openEmptyVault() {
  const core = createPhoneCore()
  const sync = createPluginFetch()
  const files: string[] = []
  const followers: ((message: object) => void)[] = []
  const getOpeningNote = () => files.filter((path) => path.endsWith('.md')).map(createNote)[0]
  const answers: Record<string, (body: { paths?: string[] }) => object> = {
    ListFiles: () => ({
      entries: files.map((path) => ({ path, name: path, isNote: path.endsWith('.md') })),
    }),
    GetOpeningNote: () => ({ note: getOpeningNote() }),
    ListRelatedNotes: ({ paths = [] }) => ({
      graphs: paths.map((path) => ({ focus: createNote(path) })),
    }),
  }
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = input instanceof Request ? input.url : String(input)
    const method = url.split('/').pop() ?? ''
    if (method === 'WatchStatus') return sync.fetch(input, init)
    if (method === 'WatchVaultChanges') {
      return answerOpenStream(init?.signal ?? new AbortController().signal, (send) => {
        followers.push(send)
      })
    }
    const answer = answers[method]
    if (!answer) return core.fetch(input, init)
    const request = new Request(input, init)
    return createJson(answer((await request.json()) as { paths?: string[] }))
  })
  app = mount(App, { attachTo: document.body })
  const plex = app
  await vi.waitFor(() => expect(plex.find('[data-testid="plex"]').exists()).toBe(true))
  await waitForStream(sync)
  await flushPromises()
  return {
    files,
    isShown: (text: string): boolean =>
      plex
        .get('section[aria-label="Plex"]')
        .findAll('*')
        .some((one) => one.text() === text && one.isVisible()),
    reportChange: (path: string) => {
      for (const send of followers) send({ paths: [path] })
    },
    tell: async (vault: Partial<WireVault>) => {
      sync.streams.at(-1)?.send(
        createStatusChange({ vaults: [createWireVault({ id: 'vault-1', ...vault })] }),
      )
      await flushPromises()
    },
  }
}

beforeEach(() => {
  phone.native.start = async () => STARTED_CORE
  vi.stubEnv('VITE_NUMEN_PLUGINS', JSON.stringify(['md.numen.views.plex.graph']))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly report: ResizeObserverCallback) {}
      observe(target: Element) {
        if (!target.classList.contains('plex-frame')) return
        const contentRect = { width: 380, height: 640 } as DOMRectReadOnly
        this.report([{ contentRect } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      unobserve = () => undefined
      disconnect = () => undefined
    },
  )
})

afterEach(() => {
  app?.unmount()
  app = undefined
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

describe('Plex of a vault with no notes on the phone', () => {
  it('does not show an empty vault before Numen Sync reports the status', async () => {
    const plex = await openEmptyVault()

    expect(plex.isShown(NO_NOTES)).toBe(false)
  })

  it('says that the notes are downloading until the first of them is drawn', async () => {
    const plex = await openEmptyVault()

    await plex.tell({ state: 'connected', phase: 'syncing' })
    await vi.waitFor(() => expect(plex.isShown(DOWNLOADING)).toBe(true))
    expect(plex.isShown(NO_NOTES)).toBe(false)

    plex.files.push('Peas.md')
    plex.reportChange('Peas.md')
    await vi.waitFor(() => expect(plex.isShown('Peas')).toBe(true))
    expect(plex.isShown(DOWNLOADING)).toBe(false)
  })

  it('says that the notes are downloading while only a picture has arrived', async () => {
    const plex = await openEmptyVault()
    await plex.tell({ state: 'connected', phase: 'syncing' })

    plex.files.push('Garden.png')
    plex.reportChange('Garden.png')
    await vi.waitFor(() => expect(app?.text()).toContain('Garden.png'))
    expect(plex.isShown(DOWNLOADING)).toBe(true)

    await plex.tell(DOWNLOADED)
    await vi.waitFor(() => expect(plex.isShown(NO_NOTES)).toBe(true))
  })

  it('draws the note that arrived as the download ended', async () => {
    const plex = await openEmptyVault()
    await plex.tell({ state: 'connected', phase: 'syncing' })
    plex.files.push('Peas.md')

    await plex.tell(DOWNLOADED)

    await vi.waitFor(() => expect(plex.isShown('Peas')).toBe(true))
    expect(plex.isShown(NO_NOTES)).toBe(false)
  })

  it('gives the reason when the first download fails', async () => {
    const plex = await openEmptyVault()

    await plex.tell({ state: 'connected', phase: 'waiting', failure: 'Check your connection.' })

    await vi.waitFor(() => expect(plex.isShown(NOT_DOWNLOADED)).toBe(true))
    expect(plex.isShown('Check your connection.')).toBe(true)
    expect(plex.isShown(NO_NOTES)).toBe(false)
  })

  it.each([
    ['whose download ended without notes', DOWNLOADED],
    ['that is not synced', { state: 'notConnected' } as const],
  ])('says that a vault %s has none', async (_which, vault) => {
    const plex = await openEmptyVault()

    await plex.tell(vault)

    await vi.waitFor(() => expect(plex.isShown(NO_NOTES)).toBe(true))
    expect(plex.isShown(DOWNLOADING)).toBe(false)
  })
})
