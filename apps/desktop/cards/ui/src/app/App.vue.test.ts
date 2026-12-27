import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, shallowRef } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { THEME_MODE, THEME_ORIGIN } from '@numen/core-client'
import { formatErrorMessage } from '@numen/result'
import { createCoreHandlerTransport } from '@numen/core-client/testing'
import { VAULT_SUMMARY, type HostServices, type PluginContext } from '@numen/plugin-host'
import type * as PluginLoader from '@numen/plugin-host'
import type { VaultRow } from '@numen/workbench'
import { APPEARANCE_WORDS } from '@/features/appearance'
import { createRoot } from './createRoot'
import { createWindow } from './window/createWindow'

/** What the desktop shell does when the window asks it to minimize: the native edge. */
const runtimeHooks = vi.hoisted(() => ({
  minimizeWindow: undefined as (() => Promise<void>) | undefined,
}))

vi.mock('@numen/plugin-host', async (importOriginal) => {
  const actual = await importOriginal<typeof PluginLoader>()
  return {
    ...actual,
    createWindowFrameControls: (...args: Parameters<typeof actual.createWindowFrameControls>) => ({
      ...actual.createWindowFrameControls(...args),
      minimize: async () => {
        await runtimeHooks.minimizeWindow?.()
      },
    }),
  }
})

// jsdom draws no layout, and the palette scrolls the highlighted row into view.
Element.prototype.scrollIntoView = () => undefined

async function* waits(): AsyncGenerator<never> {
  await new Promise<never>(() => undefined)
}

/** What the core is asked, and what it answers, during a test. */
const wire = {
  waits,
  resolveAddresses: vi.fn(),
  listPlugins: vi.fn(),
  listVaults: vi.fn(),
  tasks: (): AsyncIterable<unknown> => waits(),
  cancelTask: vi.fn(),
  requestedTasks: [] as unknown[],
  taskSignals: [] as AbortSignal[],
  listThemes: vi.fn(),
  readTheme: vi.fn(),
  writeAppearance: vi.fn(),
  themeStream: (): AsyncIterable<{ names: readonly string[] }> => waits(),
  themeSignals: [] as AbortSignal[],
}

/** What the window shows for a call the core rejects with a plain fault. */
const CORE_FAULT = 'internal error'

/** The core of every window of the test, answered from `wire`. */
const core = createCoreHandlerTransport({
  resolveAddresses: (request: unknown) => wire.resolveAddresses(request),
  listPlugins: (request: unknown) => wire.listPlugins(request),
  listVaults: (request: unknown) => wire.listVaults(request),
  listThemes: (request: unknown) => wire.listThemes(request),
  readTheme: (request: unknown) => wire.readTheme(request),
  writeAppearance: (request: unknown) => wire.writeAppearance(request),
  watchThemes: (_request: unknown, context: { signal: AbortSignal }) => {
    wire.themeSignals.push(context.signal)
    return wire.themeStream()
  },
  watchTasks: (request: unknown, context: { signal: AbortSignal }) => {
    wire.requestedTasks.push(request)
    wire.taskSignals.push(context.signal)
    return wire.tasks()
  },
  cancelTask: (request: unknown) => wire.cancelTask(request),
})

const VAULTS: readonly VaultRow[] = [
  { id: 'physics', name: 'Physics', path: '/vaults/Physics' },
  { id: 'words', name: 'Words', path: '/vaults/Words' },
]

const activateCards = (
  plugin: { register: { addTabKind: (one: unknown) => void; addView: (one: unknown) => void } },
  host: { tabs: { close?: (id: string) => void } },
) => {
  plugin.register.addTabKind({
    kind: 'review',
    component: defineComponent({
      props: { state: { type: Object, required: true } },
      setup: (props) => () => {
        const state = props.state as { vault: string; id: string }
        return h('button', { class: 'review', onClick: () => host.tabs.close?.(state.id) }, [
          `Review of ${state.vault}`,
        ])
      },
    }),
    placement: { pane: 'main', order: 0 },
    open: (vault: string, id: string) => ({ vault, id }),
    onKeyPress: (_: unknown, event: KeyboardEvent) => event.key === 'Escape',
  })
  plugin.register.addView({
    capability: VAULT_SUMMARY,
    component: defineComponent({
      props: { context: { type: Object, required: true } },
      setup: (props) => () =>
        h('i', { class: 'summary' }, `due ${(props.context as { vault: string }).vault}`),
    }),
  })
}

const MANIFEST = {
  id: 'md.numen.views.flashcards.studio',
  name: 'Cards',
  version: '1.0.0',
  frontend: {},
  permissions: ['vault:read', 'vault:write'],
  contributes: {
    viewCapabilities: [VAULT_SUMMARY],
    tabKinds: [{ kind: 'review', title: 'Review' }],
  },
}

const serveCore = (
  pluginIds: readonly string[],
  listVaults: () => Promise<readonly VaultRow[]> = async () => VAULTS,
) => {
  wire.listPlugins.mockResolvedValue({ plugins: pluginIds.map((id) => ({ id, name: id })) })
  wire.listVaults.mockImplementation(async () => ({ vaults: await listVaults() }))
}

const createDeps = (listVaults?: () => Promise<readonly VaultRow[]>) => {
  serveCore(['md.numen.views.flashcards.studio'], listVaults)
  return {
    fetch: (async () => new Response(JSON.stringify(MANIFEST))) as unknown as typeof fetch,
    importModule: async () => ({ activate: activateCards }),
  }
}

const mounted: { unmount(): void }[] = []

beforeEach(() => {
  wire.listPlugins.mockReset()
  wire.listVaults.mockReset()
  wire.listThemes.mockReset()
  wire.readTheme.mockReset()
  wire.writeAppearance.mockReset()
  wire.cancelTask.mockReset()
  wire.resolveAddresses.mockReset()
  wire.resolveAddresses.mockResolvedValue({ links: [], resolvedAddresses: [] })
  wire.listPlugins.mockResolvedValue({ plugins: [] })
  wire.listVaults.mockResolvedValue({ vaults: [] })
  wire.listThemes.mockResolvedValue({
    themes: [],
    applied: 'preset:numen',
    mode: THEME_MODE.SYSTEM,
    interfaceScale: 1,
    textScale: 1,
  })
  wire.readTheme.mockResolvedValue({ css: '' })
  wire.writeAppearance.mockResolvedValue({ error: 0, detail: '' })
})

afterEach(() => {
  for (const one of mounted.splice(0)) one.unmount()
  wire.tasks = () => wire.waits()
  wire.themeStream = () => wire.waits()
  wire.requestedTasks.length = 0
  wire.taskSignals.length = 0
  wire.themeSignals.length = 0
  runtimeHooks.minimizeWindow = undefined
  vi.useRealTimers()
})

const mountParts = (deps?: Parameters<typeof createWindow>[1]) => {
  let parts: ReturnType<typeof createWindow> | undefined
  const wrapper = mount(
    defineComponent({
      setup: () => {
        parts = createWindow(core, deps)
        return () => null
      },
    }),
  )
  mounted.push(wrapper)
  if (!parts) throw new Error('the window was not created')
  return { wrapper, parts }
}

interface LinkResolver {
  resolveLinks(text: string, vault: string): Promise<unknown>
}

interface ClosingPlugin {
  readonly identity: { readonly subscriptions: { dispose: () => void }[] }
  readonly register: { addTabKind: (one: unknown) => void }
}

const createClosingDeps = (
  onActivate: (plugin: ClosingPlugin, host: { vault: { relations?: LinkResolver } }) => void,
) => ({
  fetch: (async (url: string) =>
    new Response(
      url.includes('broken') ? 'not json' : JSON.stringify({ ...MANIFEST, id: 'md.numen.closing' }),
    )) as unknown as typeof fetch,
  importModule: async () => ({
    activate: (plugin: ClosingPlugin, host: { vault: { relations?: LinkResolver } }) => {
      onActivate(plugin, host)
      plugin.register.addTabKind({
        kind: 'review',
        component: {},
        placement: { pane: 'main', order: 0 },
      })
    },
  }),
})

describe('App', () => {
  it('says why it draws nothing when the plugins cannot be listed', async () => {
    wire.listPlugins.mockRejectedValueOnce(new Error('the window is gone'))
    wire.listVaults.mockResolvedValueOnce({ vaults: [] })

    const window = mount(createRoot(core))
    mounted.push(window)
    await flushPromises()

    expect(window.text()).toContain('No plugin views.')
    expect(window.text()).toContain(CORE_FAULT)
  })

  it('lists the vaults of the installation, as the window is served them', async () => {
    wire.listPlugins.mockResolvedValueOnce({
      plugins: [{ id: 'md.numen.missing', name: 'Missing' }],
    })
    wire.listVaults.mockResolvedValueOnce({
      vaults: [{ id: 'roots', name: 'Roots', path: '/vaults/Roots', isMissing: false }],
    })
    let shell: ReturnType<typeof createWindow> | undefined
    let initialLoading = false
    const wrapper = mount(
      defineComponent({
        setup: () => {
          shell = createWindow(core, {
            fetch: (async () =>
              new Response('not found', { status: 404 })) as unknown as typeof fetch,
          })
          initialLoading = shell.plugins.isLoading.value
          return () => null
        },
      }),
    )
    mounted.push(wrapper)
    expect(initialLoading).toBe(true)
    await flushPromises()

    expect(shell?.plugins.isLoading.value).toBe(false)
    expect(shell?.plugins.failures.value[0]).toContain('md.numen.missing:')
    expect(shell?.vaults.list.value).toStrictEqual([
      { id: 'roots', name: 'Roots', path: '/vaults/Roots' },
    ])

    const keyEvent = new KeyboardEvent('keydown', { key: 'a', cancelable: true })
    globalThis.dispatchEvent(keyEvent)
    expect(keyEvent.defaultPrevented).toBe(false)
    expect(shell?.tabs.tab.value).toBeNull()
  })

  it('lists the failure of a plugin whose manifest cannot be read, and starts the others', async () => {
    const onActivate = vi.fn()
    serveCore(['md.numen.broken', 'md.numen.closing'])
    const { parts } = mountParts(createClosingDeps(onActivate))
    await flushPromises()

    expect(parts.plugins.failures.value[0]).toContain('md.numen.broken:')
    expect(onActivate).toHaveBeenCalledOnce()
  })

  it('gives a plugin its styles and the links the core resolves', async () => {
    let relations: LinkResolver | undefined
    serveCore(['md.numen.closing'])
    const { parts } = mountParts(
      createClosingDeps((_plugin, host) => {
        relations = host.vault.relations
      }),
    )
    await flushPromises()

    expect(parts.views.styles.getUrl('md.numen.closing')).toBe(
      '/plugin/md.numen.closing/dist/styles.css',
    )
    expect(document.adoptedStyleSheets).toContain(parts.views.styles.getSheet('md.numen.closing'))
    await relations?.resolveLinks('[[Note]]', 'physics')
    expect(wire.resolveAddresses).toHaveBeenCalled()
  })

  it('lists the failure of a plugin to close, and reads no key once unmounted', async () => {
    serveCore(['md.numen.closing'])
    const { wrapper, parts } = mountParts(
      createClosingDeps((plugin) => {
        plugin.identity.subscriptions.push({
          dispose: () => {
            throw new Error('close failure')
          },
        })
      }),
    )
    await flushPromises()

    wrapper.unmount()
    await flushPromises()

    expect(parts.plugins.failures.value).toContain(formatErrorMessage(new Error('close failure')))
    const keyAfterUnmount = new KeyboardEvent('keydown', { key: 'a', cancelable: true })
    globalThis.dispatchEvent(keyAfterUnmount)
    expect(keyAfterUnmount.defaultPrevented).toBe(false)
    expect(parts.tabs.tab.value).toBeNull()
  })
})

describe('the window over a plugin that draws the review', () => {
  /** The window drawn over the plugin, as the page draws it. */
  const mountWindow = async (listVaults?: () => Promise<readonly VaultRow[]>) => {
    const window = mount(createRoot(core, createDeps(listVaults)), { attachTo: document.body })
    mounted.push(window)
    await flushPromises()
    return { window }
  }

  it('lists the vaults with the summary the plugin draws for each', async () => {
    const { window } = await mountWindow()

    expect(window.findAll('.welcome-page__row--vault')).toHaveLength(2)
    expect(window.findAll('.summary').map((one) => one.text())).toStrictEqual([
      'due physics',
      'due words',
    ])
    expect(document.adoptedStyleSheets).toHaveLength(1)
  })

  it('opens the review on a vault pressed, and goes back to the vaults when the review closes', async () => {
    const { window } = await mountWindow()

    await window.findAll('.welcome-page__row--vault')[1]!.trigger('click')
    expect(window.find('.review').text()).toBe('Review of words')
    expect(window.find('.welcome-page').exists()).toBe(false)

    await window.find('.review').trigger('click')
    expect(window.find('.review').exists()).toBe(false)
    expect(window.findAll('.welcome-page__row--vault')).toHaveLength(2)
  })

  it('opens the vault of a letter key and passes later keys to the review', async () => {
    const { window } = await mountWindow()

    globalThis.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', cancelable: true }))
    await flushPromises()
    expect(window.find('.review').text()).toBe('Review of physics')

    const escape = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })
    globalThis.dispatchEvent(escape)
    expect(escape.defaultPrevented).toBe(true)
  })

  it('says the list is being read until it is', async () => {
    let answer: (vaults: readonly VaultRow[]) => void = vi.fn()
    const { window } = await mountWindow(() => new Promise((then) => (answer = then)))

    expect(window.find('[role="status"]').text()).toBe('Loading vaults…')

    answer(VAULTS)
    await flushPromises()
    expect(window.find('.window__listing').exists()).toBe(false)
    expect(window.findAll('.welcome-page__row--vault')).toHaveLength(2)
  })

  it('lists no vault, records a notice, and finishes listing when the vaults could not be listed', async () => {
    let shell: ReturnType<typeof createWindow> | undefined
    mounted.push(
      mount(
        defineComponent({
          setup: () => {
            shell = createWindow(
              core,
              createDeps(async () => {
                throw new Error('the list is locked')
              }),
            )
            return () => null
          },
        }),
      ),
    )
    await flushPromises()

    expect(shell?.vaults.isListing.value).toBe(false)
    expect(shell?.vaults.list.value).toStrictEqual([])
    expect(shell?.notices.notices.value).toMatchObject([
      {
        text: CORE_FAULT,
        severity: 'error',
      },
    ])
  })
})

describe('the work behind the window', () => {
  it("is followed for the window's own target, listed as background tasks and aborted on unmount", async () => {
    wire.tasks = async function* () {
      yield { tasks: [{ id: 'indexing\t01A', title: 'Indexing the vault' }] }
      yield* wire.waits()
    }

    const { wrapper, parts } = mountParts(createDeps())
    await flushPromises()

    const listed: string[][] = []
    parts.backgroundTasks.watch((tasks) => listed.push(tasks.map((one) => one.label))).dispose()
    expect(wire.requestedTasks).toMatchObject([{ windowId: 'desktop.cards' }])
    expect(listed).toStrictEqual([['Indexing the vault']])
    const signal = wire.taskSignals.at(-1)
    expect(signal?.aborted).toBe(false)
    wrapper.unmount()
    expect(signal?.aborted).toBe(true)
  })
})

describe('the appearance palette', () => {
  const openPalette = async () => {
    wire.listThemes.mockResolvedValue({
      themes: [
        {
          name: 'preset:numen',
          title: 'numen',
          origin: THEME_ORIGIN.PRESET,
          pluginId: '',
          isPinned: false,
        },
        {
          name: 'plugin:org.example.themes/night',
          title: 'Night',
          origin: THEME_ORIGIN.PLUGIN,
          pluginId: 'org.example.themes',
          isPinned: true,
        },
      ],
      applied: 'preset:numen',
      mode: THEME_MODE.SYSTEM,
      interfaceScale: 1,
      textScale: 1,
    })
    wire.listPlugins.mockResolvedValueOnce({ plugins: [] })
    wire.listPlugins.mockResolvedValue({
      plugins: [{ id: 'org.example.themes', name: 'Sample Themes' }],
    })
    const window = mount(createRoot(core), { attachTo: document.body })
    mounted.push(window)
    await flushPromises()
    globalThis.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, cancelable: true }),
    )
    await flushPromises()
    return window
  }

  it('opens on Ctrl+P and offers the themes of a plugin under the name of the plugin', async () => {
    await openPalette()

    expect(document.body.textContent).toContain('Sample Themes')
    expect(document.body.textContent).toContain('Night')
    expect(document.body.textContent).toContain('numen')
  })

  it('writes the theme chosen and applies it to the page', async () => {
    wire.readTheme.mockResolvedValue({ css: ':root { color-scheme: dark; }' })
    await openPalette()
    const rows = [...document.body.querySelectorAll<HTMLElement>('[role="option"]')]
    const night = rows.find((one) => one.textContent.includes('Night'))

    night?.click()
    await flushPromises()

    expect(wire.writeAppearance).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'plugin:org.example.themes/night',
        mode: THEME_MODE.SYSTEM,
      }),
    )
    expect(wire.readTheme).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'plugin:org.example.themes/night' }),
    )
    expect(document.head.querySelector('style[data-appearance="theme"]')?.textContent).toBe(
      ':root { color-scheme: dark; }',
    )
  })

  it('reads the themes again after a theme update, watches again after a lost stream and stops with the window', async () => {
    let attempts = 0
    wire.themeStream = async function* () {
      attempts += 1
      if (attempts > 1) yield* wire.waits()
      yield { names: [] }
      yield { names: ['preset:numen'] }
      yield { names: ['preset:numen', 'plugin:org.example.themes/night'] }
      throw new Error('theme stream lost')
    }
    vi.useFakeTimers()
    const { wrapper, parts } = mountParts()
    await flushPromises()
    expect(wire.listThemes).toHaveBeenCalledTimes(3)
    expect(attempts).toBe(1)

    await vi.advanceTimersByTimeAsync(1_000)

    expect(attempts).toBe(2)
    expect(parts.notices.notices.value.map((one) => [one.text, one.severity])).toStrictEqual([
      ['lost touch with numen — the window keeps trying', 'error'],
    ])
    const signal = wire.themeSignals.at(-1)
    expect(signal?.aborted).toBe(false)
    wrapper.unmount()
    expect(signal?.aborted).toBe(true)
  })

  it('reports that the themes could not be listed at start', async () => {
    wire.listThemes.mockRejectedValue(new Error('appearance start failed'))

    const { parts } = mountParts()
    await flushPromises()

    expect(parts.notices.notices.value).toMatchObject([
      { text: APPEARANCE_WORDS.unlisted, severity: 'error' },
    ])
  })

  it('reports that the plugins could not be listed when the palette opens', async () => {
    const { parts } = mountParts()
    await flushPromises()
    wire.listPlugins.mockRejectedValueOnce(new Error('plugins offline'))

    globalThis.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, cancelable: true }),
    )
    await flushPromises()

    expect(parts.notices.notices.value).toMatchObject([{ text: CORE_FAULT, severity: 'error' }])
  })

  it('reports that the chosen theme could not be written', async () => {
    const { parts } = mountParts()
    await flushPromises()
    wire.writeAppearance.mockRejectedValueOnce(new Error('write failed'))

    await parts.appearance.onChoose('theme:preset:numen')

    expect(parts.notices.notices.value).toMatchObject([{ text: CORE_FAULT, severity: 'error' }])
  })
})

const createBarPlugin = (
  pluginId: string,
  onActivate?: (plugin: PluginContext, host: HostServices) => void,
) => ({
  manifest: {
    id: pluginId,
    name: 'Bar',
    version: '1.0.0',
    frontend: {},
    permissions: ['vault:read', 'vault:write', 'vault:manage'],
    contributes: { slots: [{ slot: 'titleBar', view: 'bar' }] },
  },
  activate: (plugin: PluginContext, host: HostServices) => {
    onActivate?.(plugin, host)
    plugin.register.addSlotView({
      id: 'bar',
      component: defineComponent({
        setup: () => {
          const vaults = shallowRef(host.vault.vaults!.getState())
          host.vault.vaults!.watch((state) => (vaults.value = state))
          return () =>
            h(
              'header',
              {
                'data-title-bar': pluginId,
                'data-maximized': String(host.ui.window!.getState().isMaximized),
                'data-platform': plugin.identity.app.platform,
              },
              [
                h('span', { 'data-title': '' }, plugin.identity.app.name),
                h('span', { 'data-vault': '' }, vaults.value.current?.name ?? ''),
                h('span', { 'data-vaults': '' }, vaults.value.vaults.map((one) => one.id).join()),
                h('button', {
                  'data-switch': 'words',
                  onClick: () => host.vault.vaults!.switchTo('words'),
                }),
              ],
            )
        },
      }),
    })
  },
})

const createBarDeps = (plugins: readonly ReturnType<typeof createBarPlugin>[]) => {
  const findPlugin = (url: string) => plugins.find((one) => url.includes(`/${one.manifest.id}/`))
  serveCore(['md.numen.views.flashcards.studio', ...plugins.map((one) => one.manifest.id)])
  return {
    fetch: (async (url: string) =>
      new Response(
        JSON.stringify(findPlugin(String(url))?.manifest ?? MANIFEST),
      )) as unknown as typeof fetch,
    importModule: async (url: string) => {
      const plugin = findPlugin(url)
      return plugin ? { activate: plugin.activate } : { activate: activateCards }
    },
  }
}

describe('the title bar of the flashcards window', () => {
  it('is not drawn while no plugin draws it, and the window draws no buttons of its own', async () => {
    const window = mount(createRoot(core, createDeps()), { attachTo: document.body })
    mounted.push(window)
    await flushPromises()

    expect(window.find('[data-title-bar]').exists()).toBe(false)
    expect(window.find('[data-control]').exists()).toBe(false)
  })

  it('is drawn by the plugin that registers the view of the slot titleBar', async () => {
    const window = mount(createRoot(core, createBarDeps([createBarPlugin('org.example.ledger')])), {
      attachTo: document.body,
    })
    mounted.push(window)
    await flushPromises()

    expect(window.find('[data-title-bar="org.example.ledger"]').exists()).toBe(true)
    expect(window.find('[data-title]').text()).toBe('numen')
  })

  it('gives the bar the vaults of the window and opens the review on the vault the bar switches to', async () => {
    const window = mount(createRoot(core, createBarDeps([createBarPlugin('org.example.ledger')])), {
      attachTo: document.body,
    })
    mounted.push(window)
    await flushPromises()

    expect(window.find('[data-vaults]').text()).toBe('physics,words')
    expect(window.find('[data-vault]').text()).toBe('')

    await window.find('[data-switch="words"]').trigger('click')
    await flushPromises()

    expect(window.find('.review').text()).toBe('Review of words')
    expect(window.find('[data-vault]').text()).toBe('Words')
  })

  it('gives the bar the state of the window', async () => {
    const window = mount(createRoot(core, createBarDeps([createBarPlugin('org.example.ledger')])), {
      attachTo: document.body,
    })
    mounted.push(window)
    await flushPromises()

    expect(window.find('[data-title-bar]').attributes('data-maximized')).toBe('false')
    expect(window.find('[data-title-bar]').attributes('data-platform')).toBe('windows')
  })

  it('is drawn by the plugin first by id, and the other plugin is reported', async () => {
    runtimeHooks.minimizeWindow = async () => {
      throw new Error('minimize failed')
    }
    let shell: ReturnType<typeof createWindow> | undefined
    let harborHost: HostServices | undefined
    const deps = createBarDeps([
      createBarPlugin('org.example.ledger'),
      createBarPlugin('org.example.harbor', (_plugin, host) => {
        harborHost = host
      }),
    ])
    mounted.push(
      mount(
        defineComponent({
          setup: () => {
            shell = createWindow(core, deps)
            return () => h('div')
          },
        }),
      ),
    )
    await flushPromises()

    expect(shell?.views.titleBar.value?.pluginId).toBe('org.example.harbor')
    expect(
      shell?.notices.notices.value.some(
        (one) => one.severity === 'error' && one.text.includes('org.example.ledger'),
      ),
    ).toBe(true)

    shell?.notices.clear('org.example.ledger')
    harborHost?.ui.window?.minimize()
    await flushPromises()
    expect(shell?.notices.notices.value).toMatchObject([
      { text: formatErrorMessage(new Error('minimize failed')), severity: 'error' },
    ])
  })

  it('draws the window at once when the bar has started, while another plugin still loads', async () => {
    vi.useFakeTimers()
    const deps = createBarDeps([createBarPlugin('org.example.ledger')])
    const window = mount(
      createRoot(core, {
        ...deps,
        importModule: (url: string) =>
          url.includes('/md.numen.views.flashcards.studio/')
            ? new Promise<object>(() => undefined)
            : deps.importModule(url),
      }),
      {
        attachTo: document.body,
      },
    )
    mounted.push(window)

    await vi.advanceTimersByTimeAsync(10)

    expect(window.find('main').exists()).toBe(true)
    expect(window.find('[data-title-bar="org.example.ledger"]').exists()).toBe(true)
  })

  it('shows the loading indicator for 3 s, then the window, and a bar once it has started', async () => {
    vi.useFakeTimers()
    let releaseImport!: () => void
    const importGate = new Promise<void>((resolve) => {
      releaseImport = resolve
    })
    const deps = createBarDeps([createBarPlugin('org.example.ledger')])
    const window = mount(
      createRoot(core, {
        ...deps,
        importModule: async (url: string) => {
          if (url.includes('/org.example.ledger/')) await importGate
          return deps.importModule(url)
        },
      }),
      {
        attachTo: document.body,
      },
    )
    mounted.push(window)

    await vi.advanceTimersByTimeAsync(3_000 - 1)
    expect(window.find('[role="status"]').exists()).toBe(true)
    expect(window.find('main').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(window.find('main').exists()).toBe(true)
    expect(window.find('[data-title-bar]').exists()).toBe(false)
    releaseImport()
    await vi.advanceTimersByTimeAsync(0)

    expect(window.find('[data-title-bar="org.example.ledger"]').exists()).toBe(true)
  })
})
