/**
 * What the application opens, with the native half and the core's side of the wire stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import type { ComponentPublicInstance } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import type * as Capacitor from '@capacitor/core'
import type * as Ui from '@numen/ui'
import { CapacitorException } from '@capacitor/core'
import { START_WORDS } from '@/features/app-start'
import { HomeScreen } from '@/pages/home'
import { PlexTab } from '@/pages/plex'
import { NOTES_PLUGIN } from '@/testing/home/fixtures/pluginFiles'
import { editNote, readDrawnText } from '@/testing/noteEditor'
import { COMPUTE_CONNECTION, SEARCH_PLUGIN } from '@/shared/testing/searchCore'
import {
  VAULTS_FOLDER,
  answerOpenStream,
  createVaultsCore,
  stubVaultsFetch,
} from '@/shared/testing/vaultsCore'
import App from './App.vue'
import type * as StartPhonePlugins from './plugins/startPhonePlugins'

const plugin = vi.hoisted(() => {
  const listeners = new Set<{ event: string; listener: (payload: object) => void }>()
  return {
    addListener: async (event: string, listener: (payload: object) => void) => {
      const added = { event, listener }
      listeners.add(added)
      return {
        remove: async () => {
          listeners.delete(added)
        },
      }
    },
    send: (event: string, payload: object) => {
      for (const one of listeners) if (one.event === event) one.listener(payload)
    },
    getPurchases: async () => ({ purchases: [] }),
    openAudio: vi.fn(async () => ({ sourceId: 'audio-session' })),
    closeAudio: vi.fn(async (_request: { sourceId: string; shouldDiscard: boolean }) => undefined),
    start: vi.fn(async () => ({
      port: 45123,
      dir: '/data',
      token: 't0ken',
      syncService: 'test.sync.service',
      accountService: 'test.account.service',
      computeService: 'test.compute.service',
      chatHistoryService: 'test.chat-history.service',
    })),
    openFile: vi.fn(async (_request: { path: string }) => undefined),
    setDarkMode: vi.fn(async (_request: { mode: string }) => undefined),
  }
})

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => plugin,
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

const reported = vi.hoisted((): unknown[] => [])

vi.mock('@numen/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof Ui>()),
  reportFailure: (error: unknown) => reported.push(error),
}))

type Answer = object | ((body: Record<string, unknown>) => object | Promise<object>)

/** The streams of the core that send nothing here: the vault, the health of the plugins and the recognized speech. */
const OPEN_STREAMS = new Set(['WatchVaultChanges', 'WatchHealth', 'Call'])

function answerWith(answers: Record<string, Answer>) {
  const requests: { method: string; body: Record<string, unknown> }[] = []
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const method = request.url.split('/').pop() ?? ''
    if (OPEN_STREAMS.has(method)) {
      return answerOpenStream(init?.signal ?? request.signal)
    }
    const text = await request.text()
    const body = (text === '' ? {} : JSON.parse(text)) as Record<string, unknown>
    requests.push({ method, body })
    const handler = answers[method]
    const payload = typeof handler === 'function' ? await handler(body) : (handler ?? {})
    return new Response(JSON.stringify(payload), {
      headers: { 'content-type': 'application/json' },
    })
  })
  return {
    getBodies: (method: string) =>
      requests.filter((one) => one.method === method).map((one) => one.body),
  }
}

const DRACULA = 'plugin:md.numen.themes.presets/dracula'
const NORD = 'plugin:md.numen.themes.presets/nord'
const THEME_CSS: Record<string, string> = {
  [DRACULA]: ':root { --numen-surface: #282a36; }',
  [NORD]: ':root { --numen-surface: #2e3440; }',
}

const note = (path: string) => ({ path, name: path.split('/').pop(), isNote: true })

type Mounted = ReturnType<typeof mount>

const getListedPaths = (app: Mounted) =>
  app
    .get('[data-testid="note-list"]')
    .findAll('[data-testid="file-row"]')
    .map((row) => row.attributes('data-path'))

const getButton = (app: Mounted, name: string) => {
  const found = app
    .findAll('button')
    .find((button) => button.attributes('aria-label') === name || button.text() === name)
  if (!found) throw new Error(`no button ${name}`)
  return found
}

const getSheetButton = (name: string): HTMLButtonElement => {
  const found = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
    (button) => button.textContent?.trim() === name,
  )
  if (!found) throw new Error(`no button ${name} in a sheet`)
  return found
}

async function tap(app: Mounted, selector: string): Promise<void> {
  await app.get(selector).trigger('click')
  await flushPromises()
}

const THEMES_CORE: Record<string, Answer> = {
  GetVaultState: { id: 'vault-1', name: 'numen' },
  ListThemes: {
    themes: [
      { name: 'preset:numen', title: 'numen', origin: 'ORIGIN_PRESET' },
      {
        name: DRACULA,
        title: 'Dracula',
        origin: 'ORIGIN_PLUGIN',
        pluginId: 'md.numen.themes.presets',
      },
      { name: NORD, title: 'Nord', origin: 'ORIGIN_PLUGIN', pluginId: 'md.numen.themes.presets' },
    ],
    appliedTheme: 'preset:numen',
    mode: 'MODE_SYSTEM',
  },
  ReadTheme: (body) => ({ css: THEME_CSS[String(body.name)] ?? '' }),
}

async function openSettings(app: Mounted): Promise<void> {
  await getButton(app, 'numen, switch vault').trigger('click')
  await flushPromises()
  document
    .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
    ?.click()
  await flushPromises()
}

async function openThemes(app: Mounted): Promise<void> {
  await openSettings(app)
  await tap(app, '[data-testid="settings-appearance"]')
  await tap(app, '[data-testid="theme"]')
}

beforeEach(() => {
  plugin.openAudio.mockClear()
  plugin.closeAudio.mockClear()
  plugin.setDarkMode.mockClear()
  plugin.openFile.mockReset()
  plugin.openFile.mockResolvedValue(undefined)
  plugin.start.mockReset()
  plugin.start.mockResolvedValue({
    port: 45123,
    dir: '/data',
    token: 't0ken',
    syncService: 'test.sync.service',
    accountService: 'test.account.service',
    computeService: 'test.compute.service',
    chatHistoryService: 'test.chat-history.service',
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  document.body.innerHTML = ''
  for (const style of document.head.querySelectorAll('style[id^="numen-theme"]')) style.remove()
  expect(reported.splice(0)).toEqual([])
})

describe('App startup and page wiring', () => {
  it('starts NumenCore once, centers Plex on the note the vault opens with and lists each file once', async () => {
    answerWith({
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: (body) =>
        body.path === 'Recipes'
          ? { entries: [note('Recipes/Soup.md')] }
          : {
              entries: [
                note('Cooking.md'),
                note('Bread.md'),
                { path: 'Recipes', name: 'Recipes', isFolder: true },
                { path: 'Guide.pdf', name: 'Guide.pdf', isAbsent: true },
              ],
            },
      ReadNote: { body: 'salt' },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.getComponent(PlexTab).props('path')).toBe('Cooking.md')
    expect(app.find('[data-testid="note-page"]').exists()).toBe(false)
    expect(getListedPaths(app)).toStrictEqual([
      'Bread.md',
      'Cooking.md',
      'Guide.pdf',
      'Recipes/Soup.md',
    ])

    app.unmount()
  })

  it('keeps Plex on its note under the new name when the vault renames the note', async () => {
    answerWith({ GetOpeningNote: { note: { path: 'Cooking.md' } } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    const plex = app.getComponent(PlexTab)

    plex.vm.$emit('change', { paths: [], renamed: [{ from: 'Cooking.md', to: 'Cookery.md' }] })
    await flushPromises()

    expect(plex.props('path')).toBe('Cookery.md')
    app.unmount()
  })

  it('opens a note chosen from the list and keeps what the person writes', async () => {
    vi.stubEnv('VITE_NUMEN_PLUGINS', JSON.stringify([NOTES_PLUGIN]))
    const bodies: Record<string, string> = { 'Cooking.md': 'salt', 'Bread.md': 'flour' }
    const core = answerWith({
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: { entries: [note('Cooking.md'), note('Bread.md')] },
      ReadNote: (body) => ({ body: bodies[String(body.path)] ?? '' }),
      WriteNote: (body) => {
        bodies[String(body.path)] = String(body.body)
        return {}
      },
    })
    const app = mount(App, { attachTo: document.body })
    onTestFinished(() => app.unmount())
    await flushPromises()

    await tap(app, '[data-testid="note-list"] [data-testid="file-row"][data-path="Cooking.md"]')
    expect(app.get('[data-testid="note-page"]').attributes('data-path')).toBe('Cooking.md')
    await vi.waitFor(() => expect(readDrawnText(app)).toContain('salt'))
    expect(app.getComponent(PlexTab).props('path')).toBe('Cooking.md')
    expect(app.getComponent(HomeScreen).props('plexPath')).toBe('Cooking.md')
    expect(app.findAll(`[data-plugin-id="${NOTES_PLUGIN}"]`)).toHaveLength(1)

    await editNote(app, 'pepper')
    await tap(app, '[data-testid="edit"]')

    expect(core.getBodies('WriteNote')).toMatchObject([{ path: 'Cooking.md', body: 'pepper' }])
    expect(readDrawnText(app)).toContain('pepper')
    await tap(app, '[data-testid="back"]')
    expect(app.get('section[aria-label="Views"]').attributes('inert')).toBeUndefined()
  })

  it('marks a file that is not downloaded', async () => {
    answerWith({
      ListFiles: (body) =>
        body.path === 'Books'
          ? { entries: [{ path: 'Books/Guide.pdf', name: 'Guide.pdf', isAbsent: true }] }
          : { entries: [note('Cooking.md'), { path: 'Books', name: 'Books', isFolder: true }] },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const getRow = (path: string) =>
      app.get(`[data-testid="note-list"] [data-testid="file-row"][data-path="${path}"]`)
    expect(getRow('Books/Guide.pdf').find('[aria-label="Not downloaded"]').exists()).toBe(true)
    expect(getRow('Cooking.md').find('[aria-label="Not downloaded"]').exists()).toBe(false)
    app.unmount()
  })

  it('downloads Books/Guide.pdf and opens it in the app of the phone, not as the previous note in Plex', async () => {
    const core = answerWith({
      GetVaultState: { id: 'vault-1', name: 'Garden', path: '/data/vaults/Garden' },
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: (body) =>
        body.path === 'Books'
          ? { entries: [{ path: 'Books/Guide.pdf', name: 'Guide.pdf', isAbsent: true }] }
          : { entries: [note('Cooking.md'), { path: 'Books', name: 'Books', isFolder: true }] },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await tap(app, 'button[aria-label="Notes"]')

    await tap(
      app,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Books/Guide.pdf"]',
    )

    expect(core.getBodies('FetchFile')).toStrictEqual([{ path: 'Books/Guide.pdf' }])
    expect(plugin.openFile.mock.calls).toStrictEqual([
      [{ path: '/data/vaults/Garden/Books/Guide.pdf' }],
    ])
    expect(app.get('section[aria-label="Notes"]').attributes('aria-hidden')).toBe('false')
    expect(app.get('section[aria-label="Plex"]').attributes('aria-hidden')).toBe('true')
    expect(app.getComponent(PlexTab).props('path')).toBe('Cooking.md')
    expect(app.find('[data-testid="note-page"]').exists()).toBe(false)
    app.unmount()
  })

  it('says plainly that the phone has no app that opens Books/Guide.pdf', async () => {
    plugin.openFile.mockRejectedValueOnce({
      message: 'No Activity found to handle Intent',
      code: 'no-app',
    })
    answerWith({
      GetVaultState: { id: 'vault-1', name: 'Garden', path: '/data/vaults/Garden' },
      ListFiles: (body) =>
        body.path === 'Books'
          ? { entries: [{ path: 'Books/Guide.pdf', name: 'Guide.pdf' }] }
          : { entries: [note('Cooking.md'), { path: 'Books', name: 'Books', isFolder: true }] },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await tap(app, 'button[aria-label="Notes"]')

    await tap(
      app,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Books/Guide.pdf"]',
    )

    expect(document.querySelector('[role="alert"]')?.textContent).toBe(
      'Guide.pdf not openedNo app on this phone opens this file',
    )
    expect(app.get('section[aria-label="Notes"]').attributes('aria-hidden')).toBe('false')
    app.unmount()
  })

  it('removes the download of a file and keeps listing it as not downloaded', async () => {
    const core = answerWith({ ListFiles: { entries: [{ path: 'Guide.pdf', name: 'Guide.pdf' }] } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    await tap(app, '[data-testid="drop-download"][data-path="Guide.pdf"]')

    expect(core.getBodies('DropDownload')).toStrictEqual([{ path: 'Guide.pdf' }])
    const row = app.get('[data-testid="note-list"] [data-testid="file-row"][data-path="Guide.pdf"]')
    expect(row.find('[aria-label="Not downloaded"]').exists()).toBe(true)
    expect(app.find('[data-testid="drop-download"]').exists()).toBe(false)
    app.unmount()
  })

  it('opens no note and says nothing for a vault without an opening note', async () => {
    answerWith({})
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.find('[data-testid="note-page"]').exists()).toBe(false)
    expect(app.find('[data-testid="notes-empty"]').exists()).toBe(true)
    expect(app.find('[data-testid="error"]').exists()).toBe(false)

    app.unmount()
  })

  it('says the formatted error when NumenCore.start rejects', async () => {
    const caughtError = new ConnectError('numen is still starting', Code.Unavailable)
    plugin.start.mockRejectedValueOnce(caughtError)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const error = app.get('[data-testid="error"]')
    expect(error.attributes('aria-label')).toBe(START_WORDS.notStarted)
    expect(error.text()).toContain('numen is still starting')

    app.unmount()
  })

  it('says Numen did not answer when NumenCore.start rejects with a native exception', async () => {
    const caughtError = new CapacitorException(
      'mkdir /data/user/0/md.numen.sample/files/vault: permission denied',
    )
    plugin.start.mockRejectedValueOnce(caughtError)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const error = app.get('[data-testid="error"]')
    expect(error.text()).toContain(START_WORDS.noAnswer)
    expect(error.text()).not.toContain('permission denied')

    app.unmount()
  })
})

const NEW_CORE = {
  port: 45124,
  dir: '/data',
  token: 'n3w-t0ken',
  syncService: 'test.sync.service',
  accountService: 'test.account.service',
  computeService: 'test.compute.service',
  chatHistoryService: 'test.chat-history.service',
}

function recordOrigins(method: string): string[] {
  const answer = globalThis.fetch
  const origins: string[] = []
  vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(input instanceof Request ? input.url : String(input))
    if (url.pathname.endsWith(`/${method}`)) origins.push(url.origin)
    return answer(input, init)
  })
  return origins
}

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
}

async function showAppAgain(): Promise<void> {
  setVisibility('hidden')
  document.dispatchEvent(new Event('visibilitychange'))
  setVisibility('visible')
  document.dispatchEvent(new Event('visibilitychange'))
  await flushPromises()
}

describe('App and a core the phone unloaded while the app was away', () => {
  afterEach(() => setVisibility('visible'))

  it('starts the core again when the app is shown and lists the vault from it, saying nothing', async () => {
    answerWith({ ListFiles: { entries: [note('Bread.md')] } })
    const origins = recordOrigins('ListFiles')
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    plugin.start.mockResolvedValue(NEW_CORE)
    origins.splice(0)

    await showAppAgain()

    expect(app.find('[data-testid="error"]').exists()).toBe(false)
    expect(getListedPaths(app)).toStrictEqual(['Bread.md'])
    expect(origins.length).toBeGreaterThan(0)
    expect(new Set(origins)).toStrictEqual(new Set(['http://127.0.0.1:45124']))
    app.unmount()
  })

  it('keeps the screen and asks the core nothing more when it is still where it was', async () => {
    answerWith({ ListFiles: { entries: [note('Bread.md')] } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    await showAppAgain()

    expect(plugin.start).toHaveBeenCalledTimes(2)
    expect(getListedPaths(app)).toStrictEqual(['Bread.md'])
    app.unmount()
  })

  it('fills the screen with the reason when the core does not start again, and lists the vault after Try again', async () => {
    answerWith({ ListFiles: { entries: [note('Bread.md')] } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    plugin.start.mockRejectedValueOnce(
      new ConnectError('the vault folder is gone', Code.Unavailable),
    )

    await showAppAgain()

    const error = app.get('[data-testid="error"]')
    expect(error.attributes('aria-label')).toBe(START_WORDS.notStarted)
    expect(error.text()).toContain('the vault folder is gone')
    expect(app.find('[data-testid="note-list"]').exists()).toBe(false)

    plugin.start.mockResolvedValue(NEW_CORE)
    await getButton(app, START_WORDS.tryAgain).trigger('click')
    await flushPromises()

    expect(app.find('[data-testid="error"]').exists()).toBe(false)
    expect(getListedPaths(app)).toStrictEqual(['Bread.md'])
    app.unmount()
  })
})

describe('App and Numen Sync', () => {
  it('enables semantic search from Settings and shows a match by meaning in Plex and Notes', async () => {
    let isOn = false
    const core = answerWith({
      GetVaultState: { id: 'vault-1', name: 'numen' },
      ListFiles: { entries: [note('Heron.md')] },
      GetSettings: {
        settingsJson: '{}',
        plugins: [{ id: SEARCH_PLUGIN, capabilities: ['search.source'], isOffByDefault: true }],
      },
      ListRows: { rows: [{ connectionId: COMPUTE_CONNECTION }] },
      WriteSettings: () => {
        isOn = true
        return {}
      },
      ListVectorRecipes: () => ({
        recipes: isOn
          ? [
              {
                recipe: 'compute',
                name: 'Numen Compute',
                size: '4096',
                width: 1024,
                isCurrent: true,
              },
            ]
          : [],
      }),
      SearchText: (body) => ({
        results:
          isOn && body.mode === 'SEARCH_MODE_MEANING'
            ? [{ path: 'Heron.md', text: 'The heron stands by the reeds.' }]
            : [],
      }),
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    expect(document.querySelector('[role="dialog"] [data-testid="open-search"]')).toBeNull()
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()
    await tap(app, '[data-testid="settings-search"]')
    const toggle = app.get(
      '[data-testid="settings-screen"] [data-testid="semantic-search"] [role="switch"]',
    )
    expect(toggle.attributes('aria-checked')).toBe('false')
    await tap(app, '[data-testid="semantic-search"] [role="switch"]')
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(core.getBodies('WriteSettings')).toEqual([
      {
        settings: [
          { keyPath: [SEARCH_PLUGIN, 'enabled'], value: 'true' },
          { keyPath: [SEARCH_PLUGIN, 'source'], value: '"connection"' },
          {
            keyPath: [SEARCH_PLUGIN, 'connections'],
            value: JSON.stringify([{ connection: COMPUTE_CONNECTION }]),
          },
        ],
      },
    ])
    expect(app.get('[data-testid="vector-recipe"]').text()).toContain('Numen Compute')
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    expect(app.find('[data-testid="settings-screen"]').exists()).toBe(false)

    await getButton(app, 'Search numen').trigger('click')
    await app.get('.search-field__input').setValue('wetland wildlife')
    await vi.waitFor(() => {
      expect(app.get('.search-results').text()).toContain('The heron stands by the reeds.')
    })
    expect(core.getBodies('SearchText').map((body) => body.mode)).toEqual([
      'SEARCH_MODE_WORDS',
      'SEARCH_MODE_MEANING',
    ])
    await tap(app, 'button[aria-label="Notes"]')
    expect(app.get('[data-testid="file-row"][data-path="Heron.md"]').text()).toContain(
      'The heron stands by the reeds.',
    )
    app.unmount()
  })

  it('switches the views and the pages with Simple until Standard is chosen, then with Standard', async () => {
    answerWith({ GetVaultState: { id: 'vault-1', name: 'numen' } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    expect(app.find('.home-screen.screen-switch--simple').exists()).toBe(true)
    expect(app.find('.home-views.screen-switch--simple').exists()).toBe(true)

    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()
    await tap(app, '[data-testid="settings-appearance"]')
    expect(app.get('[data-testid="tab-transition"]').text()).toContain('Simple')
    await tap(app, '[data-testid="tab-transition"]')
    getSheetButton('Standard').click()
    await flushPromises()
    expect(app.get('[data-testid="tab-transition"]').text()).toContain('Standard')
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    await tap(app, 'button[aria-label="Notes"]')

    expect(app.find('.home-screen.screen-switch--standard').exists()).toBe(true)
    expect(app.find('.home-views.screen-switch--standard').exists()).toBe(true)
    app.unmount()
  })

  it('lists the themes of the themes plugin in Settings, draws the one chosen and writes it into the settings', async () => {
    const core = answerWith({
      GetVaultState: { id: 'vault-1', name: 'numen' },
      ListThemes: {
        themes: [
          { name: 'preset:numen', title: 'numen', origin: 'ORIGIN_PRESET' },
          {
            name: DRACULA,
            title: 'Dracula',
            origin: 'ORIGIN_PLUGIN',
            pluginId: 'md.numen.themes.presets',
          },
          {
            name: NORD,
            title: 'Nord',
            origin: 'ORIGIN_PLUGIN',
            pluginId: 'md.numen.themes.presets',
          },
        ],
        appliedTheme: 'preset:numen',
        mode: 'MODE_SYSTEM',
      },
      ReadTheme: (body) => ({ css: THEME_CSS[String(body.name)] ?? '' }),
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()
    await tap(app, '[data-testid="settings-appearance"]')
    expect(app.get('[data-testid="theme"]').text()).toContain('Numen')
    await tap(app, '[data-testid="theme"]')
    expect(app.findAll('.choice-row').map((row) => row.text())).toEqual([
      'Numen',
      'Dracula',
      'Nord',
    ])
    await getButton(app, 'Dracula').trigger('click')
    await flushPromises()

    expect(document.getElementById('numen-theme')?.textContent).toBe(THEME_CSS[DRACULA])
    expect(core.getBodies('WriteAppearance')).toEqual([{ name: DRACULA, mode: 'MODE_SYSTEM' }])
    app.unmount()
  })

  it('keeps the dark mode setting when the theme changes and the theme when the mode changes', async () => {
    const core = answerWith(THEMES_CORE)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await openSettings(app)
    await tap(app, '[data-testid="settings-appearance"]')
    const mode = '[data-testid="dark-mode"]'
    expect(app.get(mode).text()).toContain('Dark mode')
    expect(app.get(mode).text()).toContain('Automatic')
    await tap(app, mode)
    getSheetButton('On').click()
    await flushPromises()
    expect(app.get(mode).text()).toContain('On')
    expect(document.getElementById('numen-theme-mode')?.textContent).toContain('color-scheme: dark')

    await tap(app, '[data-testid="theme"]')
    await getButton(app, 'Nord').trigger('click')
    await flushPromises()
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    await tap(app, mode)
    getSheetButton('Off').click()
    await flushPromises()
    expect(document.getElementById('numen-theme-mode')?.textContent).toContain(
      'color-scheme: light',
    )
    await tap(app, mode)
    getSheetButton('Automatic').click()
    await flushPromises()
    expect(document.getElementById('numen-theme-mode')?.textContent).toContain(
      'color-scheme: light dark',
    )
    expect(plugin.setDarkMode.mock.calls.map(([request]) => request.mode)).toEqual([
      'system',
      'dark',
      'light',
      'system',
    ])
    expect(core.getBodies('WriteAppearance')).toEqual([
      { name: 'preset:numen', mode: 'MODE_DARK' },
      { name: NORD, mode: 'MODE_DARK' },
      { name: NORD, mode: 'MODE_LIGHT' },
      { name: NORD, mode: 'MODE_SYSTEM' },
    ])
    app.unmount()
  })

  it('keeps the last dark mode choice when an earlier write of the same mode fails', async () => {
    let releaseFirst = (): void => undefined
    const firstWrite = new Promise<void>((resolve) => {
      releaseFirst = resolve
    })
    let isFirst = true
    const core = answerWith({
      ...THEMES_CORE,
      WriteAppearance: async () => {
        if (!isFirst) return {}
        isFirst = false
        await firstWrite
        return { error: 'ERROR_CODE_BODY_UNWRITABLE', detail: 'the settings file is read-only' }
      },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await openSettings(app)
    await tap(app, '[data-testid="settings-appearance"]')
    for (const choice of ['On', 'Off', 'On']) {
      await tap(app, '[data-testid="dark-mode"]')
      getSheetButton(choice).click()
      await flushPromises()
    }
    releaseFirst()
    await flushPromises()
    expect(reported.splice(0).map(String)).toEqual(['Error: the settings file is read-only'])
    expect(app.get('[data-testid="dark-mode"]').text()).toContain('On')
    expect(core.getBodies('WriteAppearance').map((body) => body.mode)).toEqual([
      'MODE_DARK',
      'MODE_DARK',
    ])
    app.unmount()
  })

  it('restores the saved dark mode setting on startup and after a failed change', async () => {
    answerWith({
      ...THEMES_CORE,
      ListThemes: { ...(THEMES_CORE.ListThemes as object), mode: 'MODE_DARK' },
      WriteAppearance: {
        error: 'ERROR_CODE_BODY_UNWRITABLE',
        detail: 'the settings file is read-only',
      },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    const style = document.getElementById('numen-theme-mode')
    expect(style?.textContent).toContain('color-scheme: dark')
    await openSettings(app)
    await tap(app, '[data-testid="settings-appearance"]')
    await tap(app, '[data-testid="dark-mode"]')
    getSheetButton('Off').click()
    await flushPromises()
    expect(reported.splice(0).map(String)).toEqual(['Error: the settings file is read-only'])
    expect(style?.textContent).toContain('color-scheme: dark')
    expect(app.get('[data-testid="dark-mode"]').text()).toContain('On')
    app.unmount()
  })

  it('draws the theme the settings apply when the app starts', async () => {
    answerWith({
      GetVaultState: { id: 'vault-1', name: 'numen' },
      ListThemes: {
        themes: [
          {
            name: NORD,
            title: 'Nord',
            origin: 'ORIGIN_PLUGIN',
            pluginId: 'md.numen.themes.presets',
          },
        ],
        appliedTheme: NORD,
        mode: 'MODE_SYSTEM',
      },
      ReadTheme: (body) => ({ css: THEME_CSS[String(body.name)] ?? '' }),
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(document.getElementById('numen-theme')?.textContent).toBe(THEME_CSS[NORD])
    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()
    await tap(app, '[data-testid="settings-appearance"]')
    expect(app.get('[data-testid="theme"]').text()).toContain('Nord')
    app.unmount()
  })

  it('writes only the theme chosen last when it is chosen while the one before is still read', async () => {
    let releaseDracula = (): void => undefined
    const draculaRead = new Promise<void>((resolve) => {
      releaseDracula = resolve
    })
    const core = answerWith({
      ...THEMES_CORE,
      ReadTheme: async (body) => {
        if (body.name === DRACULA) await draculaRead
        return { css: THEME_CSS[String(body.name)] ?? '' }
      },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await openThemes(app)

    await getButton(app, 'Dracula').trigger('click')
    await flushPromises()
    await getButton(app, 'Nord').trigger('click')
    await flushPromises()
    releaseDracula()
    await flushPromises()

    expect(document.getElementById('numen-theme')?.textContent).toBe(THEME_CSS[NORD])
    expect(core.getBodies('WriteAppearance')).toEqual([{ name: NORD, mode: 'MODE_SYSTEM' }])
    app.unmount()
  })

  it('goes back to the theme applied when the core does not write the theme chosen', async () => {
    let releaseNord = (): void => undefined
    const nordRead = new Promise<void>((resolve) => {
      releaseNord = resolve
    })
    answerWith({
      ...THEMES_CORE,
      ListThemes: { ...(THEMES_CORE.ListThemes as object), appliedTheme: NORD },
      ReadTheme: async (body) => {
        if (body.name === NORD) await nordRead
        return { css: THEME_CSS[String(body.name)] ?? '' }
      },
      WriteAppearance: {
        error: 'ERROR_CODE_BODY_UNWRITABLE',
        detail: 'the settings file is read-only',
      },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await openThemes(app)

    await getButton(app, 'Dracula').trigger('click')
    await flushPromises()
    releaseNord()
    await flushPromises()

    expect(document.getElementById('numen-theme')?.textContent).toBe(THEME_CSS[NORD])
    expect(reported.splice(0).map(String)).toEqual(['Error: the settings file is read-only'])
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    expect(app.get('[data-testid="theme"]').text()).toContain('Nord')
    app.unmount()
  })

  it('shows the theme chosen when Settings opens again', async () => {
    answerWith(THEMES_CORE)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await openThemes(app)
    await getButton(app, 'Dracula').trigger('click')
    await flushPromises()

    for (
      let step = 0;
      step < 4 && app.find('[data-testid="settings-screen"]').exists();
      step += 1
    ) {
      await getButton(app, 'Back').trigger('click')
      await flushPromises()
    }
    await openSettings(app)
    await tap(app, '[data-testid="settings-appearance"]')

    expect(app.get('[data-testid="theme"]').text()).toContain('Dracula')
    app.unmount()
  })

  it('chooses the language of dictation in Settings and keeps it when the page opens again', async () => {
    answerWith({ GetVaultState: { id: 'vault-1', name: 'numen' } })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    expect(app.find('[data-testid="settings-screen"]').exists()).toBe(false)

    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()
    const settings = app.get('[data-testid="settings-screen"]')
    expect(settings.get('h1').text()).toBe('Settings')
    expect(app.get('[data-testid="settings-dictation"]').text()).toContain('Automatic')
    await tap(app, '[data-testid="settings-dictation"]')
    expect(app.get('[data-testid="settings-screen"] h1').text()).toBe('Dictation')
    await app.get('[data-testid="settings-screen"] input').setValue('brazilian')
    await flushPromises()
    await getButton(app, 'Brazilian Portuguese').trigger('click')
    await flushPromises()

    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    expect(app.get('[data-testid="settings-dictation"]').text()).toContain('Brazilian Portuguese')
    await getButton(app, 'Back').trigger('click')
    await flushPromises()
    expect(app.find('[data-testid="settings-screen"]').exists()).toBe(false)

    app.unmount()
  })
})

describe('App and a dictation', () => {
  const CLOSED = { sourceId: 'audio-session', shouldDiscard: false }

  const startDictation = async (updated: string[] = []) => {
    answerWith({})
    const app = mount(App, {
      attachTo: document.body,
      global: {
        mixins: [
          {
            updated(this: ComponentPublicInstance) {
              updated.push(this.$options.__name ?? '')
            },
          },
        ],
      },
    })
    await flushPromises()
    await getButton(app, 'Ask Numen').trigger('click')
    expect(plugin.openAudio).not.toHaveBeenCalled()
    await getButton(app, 'Start dictation').trigger('click')
    await flushPromises()
    expect(plugin.openAudio).toHaveBeenCalledOnce()
    return app
  }

  it('records from the tap on the microphone until the tap on Stop', async () => {
    const app = await startDictation()
    expect(plugin.closeAudio).not.toHaveBeenCalled()
    await getButton(app, 'Stop dictation').trigger('click')
    await flushPromises()
    expect(plugin.closeAudio).toHaveBeenCalledExactlyOnceWith(CLOSED)
    app.unmount()
  })

  it('opens the message and records while a finger holds the chat button', async () => {
    answerWith({})
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    const button = getButton(app, 'Ask Numen')

    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await button.trigger('pointerdown', { button: 0, pointerId: 1 })
    vi.advanceTimersByTime(300)
    vi.useRealTimers()
    await flushPromises()
    expect(plugin.openAudio).toHaveBeenCalledOnce()
    expect(app.get('.message-field__box').attributes('inert')).toBeUndefined()
    expect(document.activeElement).not.toBe(app.get('.message-field textarea').element)
    expect(plugin.closeAudio).not.toHaveBeenCalled()

    button.element.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1, bubbles: true }))
    button.element.dispatchEvent(new MouseEvent('click', { detail: 1, bubbles: true }))
    await flushPromises()
    expect(plugin.closeAudio).toHaveBeenCalledExactlyOnceWith(CLOSED)
    expect(plugin.openAudio).toHaveBeenCalledOnce()
    expect(app.get('.message-field__box').attributes('inert')).toBeUndefined()
    app.unmount()
  })

  it('stops the microphone when a tap outside the message closes it', async () => {
    const app = await startDictation()
    await tap(app, '.home-foot__veil')
    expect(plugin.closeAudio).toHaveBeenCalledExactlyOnceWith(CLOSED)
    app.unmount()
  })

  it('moves the waves with the microphone and draws neither the app nor the screen again', async () => {
    const updated: string[] = []
    const app = await startDictation(updated)
    const waves = app.getComponent({ name: 'DictationWaves' })
    updated.length = 0

    for (const level of [0.3, 0.8]) {
      plugin.send('microphoneLevel', { sourceId: 'audio-session', level })
      await flushPromises()
      expect((waves.props() as { getLevel?: () => number }).getLevel?.()).toBe(level)
    }
    expect(updated.filter((name) => name === 'App' || name === 'HomeScreen')).toEqual([])
    app.unmount()
  })
})

describe('App and the vaults of the phone', () => {
  it('names the open vault on its avatar and shows the files of the vault opened from the sheet', async () => {
    const core = createVaultsCore([
      { id: 'vault-1', name: 'numen', path: '/data/vault' },
      { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` },
    ])
    const notesOf: Record<string, readonly string[]> = {
      'vault-1': ['Cooking.md'],
      'vault-2': ['Seeds.md'],
    }
    const answerCore = stubVaultsFetch(core, (method) =>
      method === 'ListFiles' ? { entries: (notesOf[core.getOpenId()] ?? []).map(note) } : {},
    )
    let releaseList!: () => void
    const waiting = new Promise<void>((resolve) => {
      releaseList = resolve
    })
    let listRequests = 0
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = new Request(input, init)
      if (request.url.endsWith('/ListVaults')) {
        listRequests += 1
        await waiting
      }
      return answerCore(request)
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    expect(getListedPaths(app)).toStrictEqual(['Cooking.md'])
    const requestsAtStart = listRequests

    await getButton(app, 'numen, switch vault').trigger('click')
    await flushPromises()
    expect(document.querySelector('[role="dialog"] [aria-label="Loading vaults"]')).not.toBeNull()
    expect(listRequests).toBe(requestsAtStart)
    releaseList()
    await flushPromises()
    const garden = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
      (button) => button.textContent?.includes('Garden'),
    )
    garden?.click()
    await flushPromises()

    expect(core.getOpenId()).toBe('vault-2')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(getButton(app, 'Garden, switch vault').exists()).toBe(true)
    expect(getListedPaths(app)).toStrictEqual(['Seeds.md'])
    app.unmount()
  })
})
