/**
 * What the phone wires once its core started: the note in focus, the errors it shows, the vault it follows, and the
 * plugin host a plugin frontend runs in. The native half and the core's side of the wire are stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import type { HostServices, PluginContext } from '@numen/plugin-host'
import { startMobileApp } from './startMobileApp'
import { startPhonePlugins } from './plugins/startPhonePlugins'
import { PHONE_VAULT_ID, createStatusChange, createWireVault } from '@/shared/testing/syncWire'

const native = vi.hoisted(() => ({
  setDarkMode: async () => undefined,
  start: vi.fn(async () => ({
    port: 45123,
    dir: '/data',
    token: 't0ken',
    syncService: 'test.sync.service',
    accountService: 'test.account.service',
    computeService: 'test.compute.service',
    chatHistoryService: 'test.chat-history.service',
    termsUrl: 'https://example.com/terms',
    privacyUrl: 'https://example.com/privacy',
    subscriptionsUrl: 'https://example.com/subscriptions',
  })),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => native,
}))

const PLEX_PLUGIN = 'org.example.plex'

const MANIFEST = {
  id: PLEX_PLUGIN,
  name: 'Plex',
  version: '1.0.0',
  protocol: 1,
  targets: ['mobile.notes'],
  permissions: ['vault:read', 'vault:write'],
  contributes: { tabKinds: [{ kind: 'plex', title: 'Plex' }] },
  frontend: {},
}

/** How the core answers a method a test names, by the last part of its path or by its service and method. */
type Replies = Readonly<Record<string, () => Response>>

function answerCore(replies: Replies = {}): string[] {
  const called: string[] = []
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input instanceof Request ? input.url : input)
    const method = url.split('/').pop() ?? ''
    called.push(method)
    const reply = replies[method] ?? replies[url.split('/').slice(-2).join('/')]
    if (reply !== undefined) return reply()
    if (url.endsWith('/WatchVaultChanges')) {
      const signal = init?.signal
      const body = new ReadableStream<Uint8Array>({
        start: (controller) => {
          signal?.addEventListener('abort', () =>
            controller.error(new DOMException('The operation was aborted.', 'AbortError')),
          )
        },
      })
      return new Response(body, { headers: { 'content-type': 'application/connect+json' } })
    }
    return new Response('{}', { headers: { 'content-type': 'application/json' } })
  })
  return called
}

const encoder = new TextEncoder()

function createEnvelope(message: object, isEnd = false): Uint8Array {
  const body = encoder.encode(JSON.stringify(message))
  const envelope = new Uint8Array(5 + body.length)
  envelope[0] = isEnd ? 2 : 0
  new DataView(envelope.buffer).setUint32(1, body.length)
  envelope.set(body, 5)
  return envelope
}

const createCoreStream = (messages: readonly object[]) => (): Response => {
  const envelopes = [
    ...messages.map((message) => createEnvelope(message)),
    createEnvelope({}, true),
  ]
  const body = new Uint8Array(envelopes.reduce((size, one) => size + one.length, 0))
  envelopes.reduce((at, one) => {
    body.set(one, at)
    return at + one.length
  }, 0)
  return new Response(body, { headers: { 'content-type': 'application/connect+json' } })
}

const createJson = (value: object) => (): Response =>
  new Response(JSON.stringify(value), { headers: { 'content-type': 'application/json' } })

// The values of FailureReason and HealthSeverity of numen.v1.
const RATE_LIMITED = 3
const SEVERITY_ERROR = 3

/** The core refusing a call to Numen Compute once the monthly limit is reached. */
const LIMITED_CALL = createCoreStream([
  {
    failure: {
      error: 22,
      failures: [{ connectionName: 'Numen agent', reason: 'limit', code: RATE_LIMITED }],
    },
  },
])

const OTHER_ITEM = {
  pluginId: 'md.numen.engines.transcription',
  key: 'model',
  severity: SEVERITY_ERROR,
  text: 'The speech model is missing',
}

const LIMIT_ITEM = {
  pluginId: 'test.compute.service',
  key: 'limit',
  severity: SEVERITY_ERROR,
  text: 'Monthly limit reached until 1 January 2027',
}

const QUESTION = {
  text: 'What is in the garden?',
  chatId: 'chat-1',
  vaultId: PHONE_VAULT_ID,
  model: { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' },
}

/** What a plugin found on the phone when it was activated. */
interface Seen {
  hasRelations?: boolean
  links?: unknown
}

async function startPlex(
  services: Awaited<ReturnType<typeof startMobileApp>>,
  seen: Seen,
): Promise<void> {
  await startPhonePlugins(services.phone, [PLEX_PLUGIN], {
    fetch: (async () => new Response(JSON.stringify(MANIFEST))) as typeof fetch,
    importModule: async () => ({
      activate: async (plugin: PluginContext, host: HostServices) => {
        seen.hasRelations = host.vault.relations !== undefined
        seen.links = await host.vault.relations?.resolveLinks('[[Bread]]')
        plugin.register.addTabKind({
          kind: 'plex',
          component: defineComponent({ setup: () => () => h('div') }),
          placement: { pane: 'main', order: 0 },
        })
        host.ui.workspace?.files.open('Bread.md')
        host.ui.workspace?.files.syncPath('plex#1', 'Soup.md')
        host.ui.workspace?.messages.showError('Soup could not be linked')
      },
    }),
  })
}

beforeEach(() => {
  native.start.mockClear()
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

describe('startMobileApp', () => {
  it('starts with no note in focus and no error, and keeps the note opened last', async () => {
    answerCore()
    const services = await startMobileApp()

    expect(services.focus.lastPath.value).toBeNull()
    expect(services.focus.failure.value).toBeNull()
    services.focus.setLastPath('Bread.md')
    expect(services.focus.lastPath.value).toBe('Bread.md')
  })

  it('lends a plugin the workspace and the relations of the phone, which resolve no link, and follows its focus', async () => {
    answerCore()
    const services = await startMobileApp()
    const seen: Seen = {}

    await startPlex(services, seen)

    expect(seen.hasRelations).toBe(true)
    expect(seen.links).toStrictEqual([])
    expect(services.focus.requested.value).toStrictEqual({ path: 'Bread.md' })
    expect(services.focus.plexPath.value).toBe('Soup.md')
    expect(services.focus.lastPath.value).toBe('Soup.md')
    expect(services.focus.failure.value).toStrictEqual({
      title: 'Action failed',
      reason: 'Soup could not be linked',
    })
  })

  it('forgets the note Plex moved to when another note is opened, so Plex can move back to it', async () => {
    answerCore()
    const { focus } = await startMobileApp()
    focus.setLastPath('Bread.md')
    focus.plexPath.value = 'Bread.md'

    focus.setLastPath('Soup.md')

    expect(focus.lastPath.value).toBe('Soup.md')
    expect(focus.plexPath.value).toBeNull()
  })

  it('forgets the note in focus, the note to open and the error when the vault changes', async () => {
    answerCore()
    const services = await startMobileApp()
    services.focus.setLastPath('Bread.md')
    services.focus.plexPath.value = 'Bread.md'
    services.focus.open('Soup.md')
    services.focus.showFailure({ title: 'Action failed', reason: 'Soup could not be linked' })

    services.focus.clear()

    expect(services.focus.lastPath.value).toBeNull()
    expect(services.focus.plexPath.value).toBeNull()
    expect(services.focus.requested.value).toBeNull()
    expect(services.focus.failure.value).toBeNull()
  })

  it('keeps the note in focus under its new name when the vault renames it', async () => {
    answerCore()
    const { focus, reportVaultChange } = await startMobileApp()
    focus.setLastPath('Bread.md')
    focus.plexPath.value = 'Bread.md'

    reportVaultChange({
      paths: [],
      renamed: [
        { from: 'Soup.md', to: 'Broth.md' },
        { from: 'Bread.md', to: 'Loaf.md' },
      ],
    })

    expect(focus.lastPath.value).toBe('Loaf.md')
    expect(focus.plexPath.value).toBe('Loaf.md')
  })

  it('shows the error a plugin fails with', async () => {
    answerCore()
    const services = await startMobileApp()

    services.phone.onError(PLEX_PLUGIN, new Error('the plex stopped'))

    expect(services.focus.failure.value).toStrictEqual({
      title: 'Plugin failed',
      reason: 'It stopped with an unexpected error',
    })
  })

  it('loads each plugin shipped with the app', async () => {
    const called = answerCore()
    vi.stubEnv('VITE_NUMEN_PLUGINS', JSON.stringify([PLEX_PLUGIN]))

    await startMobileApp()

    await vi.waitFor(() => expect(called).toContain('manifest.json'))
  })

  it('is loading the plugins at its start, and no longer once a shipped plugin failed', async () => {
    answerCore({ 'manifest.json': () => new Response('', { status: 404 }) })
    vi.stubEnv('VITE_NUMEN_PLUGINS', JSON.stringify([PLEX_PLUGIN]))

    const { phone } = await startMobileApp()

    expect(phone.loading.isLoading.value).toBe(true)
    await vi.waitFor(() => expect(phone.loading.isLoading.value).toBe(false))
    expect(phone.loading.tabFailure.value).toBe('The plugin stopped with an unexpected error')
  })

  it('says until when the monthly limit is reached, from the health of Numen Compute', async () => {
    answerCore({
      Call: LIMITED_CALL,
      WatchHealth: createCoreStream([{ items: [OTHER_ITEM, LIMIT_ITEM] }]),
    })
    const services = await startMobileApp()

    const reply = await services.agent.ask(QUESTION, () => undefined)

    expect(reply).toStrictEqual({ ok: false, error: 'Monthly limit reached until 1 January 2027' })
  })

  it('says the same of a dictation at the limit', async () => {
    answerCore({
      Call: LIMITED_CALL,
      WatchHealth: createCoreStream([{ items: [OTHER_ITEM, LIMIT_ITEM] }]),
    })
    const services = await startMobileApp()

    const reply = await services.dictation.follow(
      'kitchen',
      new AbortController().signal,
      () => undefined,
    )

    expect(reply).toStrictEqual({ ok: false, error: 'Monthly limit reached until 1 January 2027' })
  })

  it('says that the limit is reached with no date when the health of Numen Compute has no limit', async () => {
    answerCore({ Call: LIMITED_CALL, WatchHealth: createCoreStream([{ items: [OTHER_ITEM] }]) })
    const services = await startMobileApp()

    const reply = await services.agent.ask(QUESTION, () => undefined)

    expect(reply).toStrictEqual({ ok: false, error: 'Limit reached' })
  })

  it('follows the Numen Sync status of the vault the phone shows', async () => {
    const other = createWireVault({ id: 'vault-other', state: 'connected' })
    answerCore({
      GetVaultState: createJson({ id: PHONE_VAULT_ID, name: 'numen' }),
      WatchStatus: () =>
        new Response(
          `data: ${JSON.stringify(createStatusChange({ vaults: [other, createWireVault()] }))}\n\n`,
          {
            headers: { 'content-type': 'text/event-stream' },
          },
        ),
    })
    const services = await startMobileApp()
    const following = new AbortController()

    const first = await services.sync.watchStatus(following.signal).next()
    following.abort()

    expect(first.done).toBe(false)
    expect(first.done === true ? undefined : first.value.vault).toMatchObject({
      id: PHONE_VAULT_ID,
      state: 'notConnected',
    })
  })

  it('asks the service of Numen Compute for the used allowance only when it is read', async () => {
    const usage = { percent: 42, resetsAt: '2027-01-13T21:38:47Z' }
    const called = answerCore({ 'test.compute.service/GetUsage': createJson(usage) })
    const services = await startMobileApp()
    await flushPromises()
    expect(called).not.toContain('GetUsage')

    const read = await services.menu.usage.getUsage()

    expect(read).toStrictEqual({ ok: true, value: usage })
  })

  it('follows the changes of the vault through the core', async () => {
    const called = answerCore()
    const services = await startMobileApp()
    const following = new AbortController()

    const changes = services.watchVault(following.signal)[Symbol.asyncIterator]()
    const next = changes.next()
    await flushPromises()
    following.abort()
    await next.catch(() => undefined)

    expect(called).toContain('WatchVaultChanges')
  })
})
