import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, type PropType } from 'vue'
import { mount } from '@vue/test-utils'
import { createCustomTabKind, pickCustomTabParts } from '../tab-kinds'
import { createPluginStyles } from '../styles'
import {
  NOTE_EDITOR,
  type NoteEditorContext,
  type NoteTabState,
} from '@numen/plugin-sdk'
import { createMockBackgroundTaskHost } from '@numen/plugin-sdk/testing'
import { createMockManifest } from '@numen/core-client/testing'
import { STUB_COMPONENT, STUB_CONNECTIONS } from '../testing/stubComponent'
import { createTestHostDeps, createTestPluginHost, type TestHostDeps } from '../testing/hostDeps'
import type { NoteBuffer } from './types'

const CONVERSATION = 'md.numen.views.agent.chat.conversation'

const NO_HOST = createTestHostDeps({
  target: 'desktop.editor',
  registerKind: () => () => undefined,
})

describe('createPluginHost', () => {
  function createMockDeps(): {
    deps: TestHostDeps
    registeredKinds: unknown[]
    extensionReaders: Map<string, unknown>
  } {
    const registeredKinds: unknown[] = []
    const extensionReaders = new Map<string, unknown>()

    const deps: TestHostDeps = {
      getCommandDeclarations: () => [
        {
          pluginId: 'sample.plugin',
          id: 'test.run',
          title: 'Run Test',
        },
      ],
      target: 'desktop.editor',
      registerKind: vi.fn((kind) => {
        registeredKinds.push(kind)
        return () => {
          const index = registeredKinds.indexOf(kind)
          if (index !== -1) registeredKinds.splice(index, 1)
        }
      }),
      registerExtensionReader: vi.fn((ext, reader) => {
        extensionReaders.set(ext, reader)
        return () => {
          extensionReaders.delete(ext)
        }
      }),
      getReaderExtensions: vi.fn(
        (_pluginId: string, readerId: string) =>
          ({ 'custom-pdf': ['cpdf', 'cpdf2'], reader1: ['ext1'] })[readerId] ?? [],
      ),
      openTab: vi.fn(async () => 'tab-1'),
      getSetting: vi.fn((_pluginId, key) => (key === 'fontSize' ? 14 : undefined)),
      watchSetting: vi.fn(() => ({ dispose: vi.fn() })),
    }

    return { deps, registeredKinds, extensionReaders }
  }

  it('manages readers, tab kinds, commands, and settings', async () => {
    const { deps, registeredKinds, extensionReaders } = createMockDeps()
    const host = createTestPluginHost(deps)
    host.keybindings.registerKeybindings('sample.plugin', [
      { key: 'ctrl+shift+k', command: 'test.run' },
    ])
    const ctx = host.lifecycle.createContext(
      'sample.plugin',
      createMockManifest('sample.plugin', {
        name: 'Sample',
        permissions: ['vault:read'],
        readers: ['custom-pdf'],
        tabKinds: ['my-tab'],
        commands: ['test.run'],
      }),
    )

    // Register reader
    const readerSub = ctx.plugin.register.reader({
      id: 'custom-pdf',
      component: STUB_COMPONENT,
      title: 'Custom PDF',
    })

    expect(deps.registerKind).toHaveBeenCalled()
    expect(extensionReaders.has('cpdf')).toBe(true)
    expect(extensionReaders.has('cpdf2')).toBe(true)
    expect(host.registered.getRegisteredReaders()).toHaveLength(1)

    // Register tab kind
    const tabSub = ctx.plugin.register.tabKind({
      kind: 'my-tab',
      component: STUB_COMPONENT,
      title: 'My Tab',
    })
    expect(host.registered.getRegisteredTabKinds()).toHaveLength(1)
    expect(registeredKinds).toHaveLength(2)

    // Register command
    let executed = false
    const cmdSub = ctx.plugin.register.command({
      id: 'test.run',
      handler: async () => {
        executed = true
      },
    })
    expect(host.commands.hasCommand('sample.plugin:test.run')).toBe(true)
    expect(host.registered.getRegisteredCommands()).toHaveLength(1)

    // Palette commands
    const palette = host.commands.getPaletteCommands()
    expect(palette).toHaveLength(1)
    expect(palette[0]?.id).toBe('sample.plugin:test.run')

    // Execute command
    await host.commands.executeCommand('sample.plugin:test.run', {
      path: '',
      title: '',
      type: 'note',
      isFolder: false,
      others: [],
      tab: '',
    })
    expect(executed).toBe(true)

    // Shortcut matching
    executed = false
    const event = new KeyboardEvent('keydown', {
      key: 'k',
      ctrlKey: true,
      shiftKey: true,
    })
    const handled = host.commands.handleShortcut(event, async () => ({
      path: '',
      title: '',
      type: 'note',
      isFolder: false,
      others: [],
      tab: '',
    }))
    expect(handled).toBe(true)
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(executed).toBe(true)

    // Cleanups via dispose
    cmdSub.dispose()
    expect(host.commands.hasCommand('sample.plugin:test.run')).toBe(false)

    readerSub.dispose()
    expect(extensionReaders.has('cpdf')).toBe(false)

    tabSub.dispose()
    expect(host.registered.getRegisteredTabKinds()).toHaveLength(0)
  })

  it('disposes all registrations when plugin is disposed', () => {
    const { deps, extensionReaders } = createMockDeps()
    const host = createTestPluginHost({
      ...deps,
      getCommandDeclarations: () => [
        {
          pluginId: 'disposable.plugin',
          id: 'cmd1',
          title: 'Cmd 1',
        },
      ],
    })
    const ctx = host.lifecycle.createContext(
      'disposable.plugin',
      createMockManifest('disposable.plugin', { readers: ['reader1'], commands: ['cmd1'] }),
    )

    ctx.plugin.register.reader({
      id: 'reader1',
      component: STUB_COMPONENT,
    })
    ctx.plugin.register.command({
      id: 'cmd1',
      handler: vi.fn(() => Promise.resolve()),
    })

    expect(extensionReaders.has('ext1')).toBe(true)
    expect(host.commands.hasCommand('disposable.plugin:cmd1')).toBe(true)

    host.lifecycle.disposePlugin('disposable.plugin')

    expect(extensionReaders.has('ext1')).toBe(false)
    expect(host.commands.hasCommand('disposable.plugin:cmd1')).toBe(false)
    expect(host.registered.getRegisteredReaders()).toHaveLength(0)
  })

  it('handles reader extensions fallback, missing tab state on open, and non-function registerEditor return', async () => {
    const onError = vi.fn()
    let extCallback: ((path: string, selector?: Record<string, unknown>) => void) | undefined
    const stateMap = new Map<string, Record<string, unknown>>()
    const registerExtensionReader = vi.fn((_ext, cb) => {
      extCallback = cb
      return vi.fn()
    })

    // Host without getReaderExtensions does not register extension readers
    const hostNoExt = createTestPluginHost({
      target: 'desktop.editor',
      registerKind: vi.fn(() => vi.fn()),
      registerExtensionReader,
      openTab: vi.fn(async () => 't1'),
      registerEditor: vi.fn(() => undefined as unknown as () => void),
    })
    const ctxNoExt = hostNoExt.lifecycle.createContext(
      'noext.plugin',
      createMockManifest('noext.plugin', {
        name: 'No ext',
        permissions: ['vault:read'],
        readers: ['r-noext'],
        tabKinds: ['void-editor'],
      }),
    )
    ctxNoExt.plugin.register.reader({ id: 'r-noext', component: STUB_COMPONENT })
    expect(registerExtensionReader).not.toHaveBeenCalled()
    const tabSubVoid = ctxNoExt.plugin.register.tabKind({
      kind: 'void-editor',
      component: STUB_COMPONENT,
    })
    expect(() => tabSubVoid.dispose()).not.toThrow()

    // Host with getReaderExtensions and getTabState returning undefined vs object
    const hostWithExt = createTestPluginHost({
      target: 'desktop.editor',
      registerKind: vi.fn(() => vi.fn()),
      registerExtensionReader,
      getReaderExtensions: () => ['pdf'],
      openTab: vi.fn(async () => 't1'),
      getTabState: (id) => stateMap.get(id),
      onError,
    })
    hostWithExt.lifecycle
      .createContext('ext.plugin', createMockManifest('ext.plugin', { readers: ['r-pdf'] }))
      .plugin.register.reader({ id: 'r-pdf', component: STUB_COMPONENT })
    expect(extCallback).toBeDefined()

    // When getTabState returns undefined, selector assignment is skipped without error
    extCallback!('doc.pdf', { page: 5 })
    await new Promise((r) => setTimeout(r, 0))
    expect(onError).not.toHaveBeenCalled()

    // When getTabState returns an object, selector is copied onto it
    const tabState: Record<string, unknown> = {}
    stateMap.set('t1', tabState)
    const sel = { page: 5 }
    extCallback!('doc.pdf', sel)
    await new Promise((r) => setTimeout(r, 0))
    expect(tabState.selector).toEqual({ page: 5 })
    expect(tabState.selector).not.toBe(sel)
  })

  it('calls closeTabsForPlugin when plugin is disposed', () => {
    const { deps } = createMockDeps()
    const closeTabsForPlugin = vi.fn()
    const host = createTestPluginHost({ ...deps, closeTabsForPlugin })

    host.lifecycle.disposePlugin('test.plugin')
    expect(closeTabsForPlugin).toHaveBeenCalledWith('test.plugin')
  })

  it('gives each plugin its own notices and clears them when the plugin is disposed', () => {
    const { deps } = createMockDeps()
    const notices = { show: vi.fn(), setTasks: vi.fn() }
    const getNotices = vi.fn(() => notices)
    const clearNotices = vi.fn()
    const host = createTestPluginHost({ ...deps, getNotices, clearNotices })

    host.lifecycle.createContext('test.plugin').host.ui.notices.show('Saved.')
    host.lifecycle.disposePlugin('test.plugin')

    expect(getNotices).toHaveBeenCalledWith('test.plugin')
    expect(notices.show).toHaveBeenCalledWith('Saved.')
    expect(clearNotices).toHaveBeenCalledWith('test.plugin')
  })

  it('drops what a plugin reports where the window offers no notices', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)

    expect(() =>
      host.lifecycle.createContext('test.plugin').host.ui.notices.show('Saved.'),
    ).not.toThrow()
  })

  it('gives each plugin the task host for its own id', () => {
    const { deps } = createMockDeps()
    const tasks = { watch: vi.fn(), watchAll: vi.fn() }
    const getTasks = vi.fn(() => tasks)
    const host = createTestPluginHost({ ...deps, getTasks })

    const handler = vi.fn()
    host.lifecycle.createContext('test.plugin').host.work.tasks?.watch(handler)

    expect(tasks.watch).toHaveBeenCalledWith(handler)
    expect(getTasks).toHaveBeenCalledWith('test.plugin')
  })

  it('gives a plugin no task host where the window offers none', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)

    expect(host.lifecycle.createContext('test.plugin').host.work.tasks).toBeUndefined()
  })

  it('gives every plugin the background tasks of the window', () => {
    const { deps } = createMockDeps()
    const backgroundTasks = createMockBackgroundTaskHost()
    const host = createTestPluginHost({ ...deps, getBackgroundTasks: () => backgroundTasks })

    const first = vi.fn()
    const second = vi.fn()
    host.lifecycle.createContext('test.plugin').host.work.backgroundTasks?.watch(first)
    host.lifecycle.createContext('other.plugin').host.work.backgroundTasks?.watch(second)

    expect(first).toHaveBeenCalled()
    expect(second).toHaveBeenCalled()
    expect(backgroundTasks.watch).toBeDefined()
  })

  it('gives a plugin no background tasks where the window offers none', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost({ ...deps, getBackgroundTasks: () => undefined })

    expect(host.lifecycle.createContext('test.plugin').host.work.backgroundTasks).toBeUndefined()
    expect(
      createTestPluginHost(deps).lifecycle.createContext('test.plugin').host.work.backgroundTasks,
    ).toBeUndefined()
  })

  it('files the health items of a plugin under its own id', async () => {
    const { deps } = createMockDeps()
    const filed: string[] = []
    const host = createTestPluginHost({
      ...deps,
      health: {
        reportHealth: (pluginId, item) => {
          filed.push(`${pluginId} ${item.key}`)
          return Promise.resolve()
        },
        clearHealth: (pluginId, key) => {
          filed.push(`${pluginId} -${key}`)
          return Promise.resolve()
        },
      },
    })

    const health = host.lifecycle.createContext('org.example.atlas').plugin.health
    await health?.report({ key: 'connection', severity: 'error', text: 'Choose a connection' })
    await health?.clear('connection')

    expect(filed).toStrictEqual(['org.example.atlas connection', 'org.example.atlas -connection'])
  })

  it('delegates getSetting and watchSetting through host', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)

    expect(host.lifecycle.getSetting('test.plugin', 'fontSize')).toBe(14)
    expect(deps.getSetting).toHaveBeenCalledWith('test.plugin', 'fontSize')

    const handler = vi.fn()
    const sub = host.lifecycle.watchSetting('test.plugin', 'fontSize', handler)
    expect(deps.watchSetting).toHaveBeenCalledWith('test.plugin', 'fontSize', expect.any(Function))
    expect(sub).toHaveProperty('dispose')
  })

  it('gives a plugin the editor settings of the window and follows them for it', async () => {
    const { deps: baseDeps } = createMockDeps()
    const held: { value: { lineNumbers: boolean; softWrap: boolean } | undefined } = {
      value: undefined,
    }
    const handlers: ((settings: {
      lineNumbers: boolean
      softWrap: boolean
    }) => void | Promise<void>)[] = []
    const unsubscribe = vi.fn()
    const deps: TestHostDeps = {
      ...baseDeps,
      getEditorSettings: vi.fn(() => held.value),
      watchEditorSettings: vi.fn((_pluginId, handler) => {
        handlers.push(handler)
        return { dispose: unsubscribe }
      }),
    }
    const settings =
      createTestPluginHost(deps).lifecycle.createContext('test.plugin').plugin.settings
    const handler = vi.fn()

    expect(settings.getEditor()).toBeUndefined()
    const subscription = settings.onEditorChange(handler)
    held.value = { lineNumbers: true, softWrap: true }
    await handlers[0]?.(held.value)

    expect(deps.watchEditorSettings).toHaveBeenCalledWith('test.plugin', expect.any(Function))
    expect(settings.getEditor()).toStrictEqual({ lineNumbers: true, softWrap: true })
    expect(handler).toHaveBeenCalledExactlyOnceWith({ lineNumbers: true, softWrap: true })
    subscription.dispose()
    expect(unsubscribe).toHaveBeenCalledOnce()
  })

  it('gives a plugin no editor settings where the window offers none', () => {
    const { deps } = createMockDeps()
    const settings =
      createTestPluginHost(deps).lifecycle.createContext('test.plugin').plugin.settings

    expect(settings.getEditor()).toBeUndefined()
    expect(() => settings.onEditorChange(vi.fn()).dispose()).not.toThrow()
  })

  it('rejects manifest registration when context already exists', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)
    const initialManifest = createMockManifest('test.plugin', { name: 'Original' })
    host.lifecycle.createContext('test.plugin', initialManifest)

    expect(() => {
      host.lifecycle.registerManifest(
        'test.plugin',
        createMockManifest('test.plugin', {
          name: 'Tampered',
          version: '2.0.0',
          permissions: ['vault:read'],
        }),
      )
    }).toThrow('Cannot replace the manifest for plugin "test.plugin" while its context is cached')
  })

  it('isolates crashing plugin components with error boundary fallback', async () => {
    const CrashingComponent = defineComponent({
      name: 'CrashingComponent',
      setup() {
        return () => {
          throw new Error('Simulated plugin component render crash')
        }
      },
    })

    const Wrapper = createCustomTabKind(
      'crashing.plugin',
      pickCustomTabParts({ kind: 'test.kind', component: CrashingComponent }),
      { ...NO_HOST, styles: createPluginStyles() },
    ).pane
    const wrapper = mount(Wrapper, {
      props: { state: { path: '/test/note.md' } },
    })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.plugin-error-fallback').exists()).toBe(true)
    expect(wrapper.text()).toContain('Plugin "crashing.plugin" crashed')
    expect(wrapper.text()).toContain('Simulated plugin component render crash')
  })

  it('encapsulates plugin view and stylesheet within Shadow DOM container', async () => {
    const SampleComponent = defineComponent({
      name: 'SampleComponent',
      setup() {
        return () => h('div', { class: 'sample-content' }, 'Plugin Content')
      },
    })

    const styles = createPluginStyles()
    styles.register('sample.plugin', '/plugin/sample.plugin/styles.css')
    const Wrapper = createCustomTabKind(
      'sample.plugin',
      pickCustomTabParts({ kind: 'test.kind', component: SampleComponent }),
      { ...NO_HOST, styles },
    ).pane
    const wrapper = mount(Wrapper, {
      props: { state: {} },
      attachTo: document.body,
    })
    await wrapper.vm.$nextTick()

    const hostDiv = wrapper.element as HTMLElement
    expect(hostDiv.classList.contains('plugin-pane-wrapper')).toBe(true)
    expect(hostDiv.getAttribute('data-plugin-id')).toBe('sample.plugin')
    expect(hostDiv.shadowRoot).not.toBeNull()

    const shadow = hostDiv.shadowRoot!
    const link = shadow.querySelector('link[rel="stylesheet"]')
    expect(link).not.toBeNull()
    expect(link?.getAttribute('href')).toBe('/plugin/sample.plugin/styles.css')
    expect(shadow.querySelector('.sample-content')?.textContent).toBe('Plugin Content')

    expect(document.head.querySelector('link[data-plugin-id="sample.plugin"]')).toBeNull()

    wrapper.unmount()
  })

  it('draws a view one plugin declares into the element of another', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)
    const conversation = defineComponent({
      props: { context: { type: Object, required: true } },
      setup: (props) => () => h('p', (props.context as { vault: string }).vault),
    })
    host.lifecycle
      .createContext(
        'md.numen.views.agent.chat',
        createMockManifest('md.numen.views.agent.chat', {
          permissions: ['vault:read', 'vault:write'],
          viewCapabilities: [CONVERSATION],
        }),
      )
      .plugin.register.view({ capability: CONVERSATION, component: conversation })
    const panel = document.createElement('section')

    const mounted = host.lifecycle
      .createContext(
        'org.example.sample',
        createMockManifest('org.example.sample', { permissions: ['vault:read', 'vault:write'] }),
      )
      .host.ui.mountView(CONVERSATION, panel, { connections: STUB_CONNECTIONS, vault: 'samples' })
    expect(panel.textContent).toBe('samples')

    mounted.dispose()
    expect(panel.textContent).toBe('')
  })

  it('takes a drawn view away with the plugin that declared it', () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)
    const conversation = defineComponent({ setup: () => () => h('p', 'conversation') })
    host.lifecycle
      .createContext(
        'md.numen.views.agent.chat',
        createMockManifest('md.numen.views.agent.chat', {
          permissions: ['vault:read', 'vault:write'],
          viewCapabilities: [CONVERSATION],
        }),
      )
      .plugin.register.view({ capability: CONVERSATION, component: conversation })
    const panel = document.createElement('section')
    host.lifecycle
      .createContext(
        'org.example.sample',
        createMockManifest('org.example.sample', { permissions: ['vault:read', 'vault:write'] }),
      )
      .host.ui.mountView(CONVERSATION, panel, { connections: STUB_CONNECTIONS })

    host.lifecycle.disposePlugin('md.numen.views.agent.chat')

    expect(panel.textContent).toBe('')
  })

  it('routes a drop to the handler another plugin registered until it is disposed', async () => {
    const { deps } = createMockDeps()
    const host = createTestPluginHost(deps)
    host.lifecycle
      .createContext(
        'md.numen.links',
        createMockManifest('md.numen.links', {
          permissions: ['vault:read'],
          dropTypes: ['text/uri-list'],
        }),
      )
      .plugin.register.dropHandler?.({
        types: ['text/uri-list'],
        drop: async (folder, data) => [`${folder}/${data['text/uri-list']}.md`],
      })
    const drops = host.lifecycle.createContext(
      'md.numen.views.file.tree',
      createMockManifest('md.numen.views.file.tree', {
        name: 'Tree',
        permissions: ['vault:write'],
      }),
    ).host.ui.drops

    expect(drops?.canDrop(['text/uri-list'])).toBe(true)
    expect(await drops?.drop('talks', { 'text/uri-list': 'clip' })).toEqual(['talks/clip.md'])

    host.lifecycle.disposePlugin('md.numen.links')
    expect(drops?.canDrop(['text/uri-list'])).toBe(false)
  })
})

/** The window's store of open notes, reduced to what a view reads, recording the ids it opens and closes. */
type NoteStore = NoteBuffer & { readonly opened: string[]; readonly closed: string[] }

function createNoteStore(): NoteStore {
  const paths = new Map<string, string>()
  const opened: string[] = []
  const closed: string[] = []
  const ignore = () => undefined
  return {
    opened,
    closed,
    open: (id, path) => {
      opened.push(id)
      paths.set(id, path)
    },
    reload: ignore,
    close: async (id) => {
      closed.push(id)
      return paths.delete(id)
    },
    setBody: ignore,
    save: ignore,
    keep: ignore,
    take: ignore,
    flushPending: async () => undefined,
    getOpenNote: (id) => {
      const path = paths.get(id) ?? ''
      return { path, body: path ? `Body of ${path}` : '', state: 'clean' }
    },
    getErrorMessage: () => '',
  }
}

describe('a view mounted by a plugin', () => {
  // The note editor view of the notes plugin, reduced: like the real one it shows the state the
  // host passes it, which the host keeps in the window's store of open notes.
  const createHost = (registerNow = true, store: NoteStore | undefined = createNoteStore()) => {
    const host = createTestPluginHost({
      target: 'desktop.editor',
      registerKind: () => vi.fn(),
      registerExtensionReader: () => vi.fn(),
      openTab: () => Promise.resolve('tab'),
      getNoteBuffer: () => store,
    } as unknown as TestHostDeps)
    const notesPlugin = host.lifecycle.createContext(
      'md.numen.notes',
      createMockManifest('md.numen.notes', {
        name: 'Notes',
        permissions: ['vault:read', 'vault:write'],
        viewCapabilities: [NOTE_EDITOR],
      }),
    )
    const chatPlugin = host.lifecycle.createContext(
      'md.numen.views.agent.chat',
      createMockManifest('md.numen.views.agent.chat', { viewCapabilities: [CONVERSATION] }),
    )
    const registerViews = () => {
      notesPlugin.plugin.register.view({
        capability: NOTE_EDITOR,
        component: defineComponent({
          props: {
            context: { type: Object as PropType<NoteEditorContext>, required: true },
            state: { type: Object as PropType<NoteTabState>, required: true },
          },
          setup: (props) => () => h('div', props.state.body.value),
        }),
      })
      chatPlugin.plugin.register.view({
        capability: CONVERSATION,
        component: defineComponent({ setup: () => () => h('p', 'conversation') }),
      })
    }
    if (registerNow) registerViews()
    const createCaller = (permissions: string[]) =>
      host.lifecycle.createContext(
        'md.numen.caller',
        createMockManifest('md.numen.caller', { name: 'Caller', permissions }),
      )
    return { opened: store?.opened ?? [], createCaller, registerViews }
  }
  const settle = async () => {
    await new Promise((resolve) => setTimeout(resolve, 20))
    await nextTick()
  }

  it('refuses to mount a view with a note path to a plugin without vault:read', async () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')

    expect(() =>
      createCaller([]).host.ui.mountView(NOTE_EDITOR, element, { path: 'Notes/Example.md' }),
    ).toThrow(/vault:read/)
    await settle()

    expect(opened).toStrictEqual([])
    expect(element.textContent).toBe('')
  })

  it('refuses to mount the note editor with an empty context to a plugin without vault:read', async () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')

    expect(() => createCaller([]).host.ui.mountView(NOTE_EDITOR, element, { path: '' })).toThrow(
      /vault:read/,
    )
    await settle()

    expect(opened).toStrictEqual([])
    expect(element.textContent).toBe('')
  })

  it('refuses to mount the note editor with a path that reads falsy first and set afterwards', async () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')
    let reads = 0
    const context: NoteEditorContext = {
      get path() {
        return reads++ === 0 ? '' : 'Notes/Example.md'
      },
    }

    expect(() => createCaller([]).host.ui.mountView(NOTE_EDITOR, element, context)).toThrow(
      /vault:read/,
    )
    await settle()

    expect(opened).toStrictEqual([])
    expect(element.textContent).toBe('')
  })

  it('refuses to mount the note editor with a context that hides its path from in', async () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')
    const context = new Proxy({} as NoteEditorContext, {
      has: () => false,
      get: (_target, key) => (key === 'path' ? 'Notes/Example.md' : undefined),
    })

    expect(() => createCaller([]).host.ui.mountView(NOTE_EDITOR, element, context)).toThrow(
      /vault:read/,
    )
    await settle()

    expect(opened).toStrictEqual([])
    expect(element.textContent).toBe('')
  })

  it('refuses to mount the note editor whose path is set after the mount, before the view exists', async () => {
    const { opened, createCaller, registerViews } = createHost(false)
    const element = document.createElement('div')
    const context: { path?: string } = {}

    expect(() =>
      createCaller([]).host.ui.mountView(NOTE_EDITOR, element, context as NoteEditorContext),
    ).toThrow(/vault:read/)
    context.path = 'Notes/Example.md'
    registerViews()
    await settle()

    expect(opened).toStrictEqual([])
    expect(element.textContent).toBe('')
  })

  it('refuses to mount the note editor to a plugin that holds vault:read and not vault:write', () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')

    expect(() =>
      createCaller(['vault:read']).host.ui.mountView(NOTE_EDITOR, element, {
        path: 'Notes/Example.md',
      }),
    ).toThrow(/vault:write/)
    expect(opened).toStrictEqual([])
  })

  it('mounts a view with a note path for a plugin with vault:read and vault:write', async () => {
    const { createCaller } = createHost()
    const element = document.createElement('div')

    createCaller(['vault:read', 'vault:write']).host.ui.mountView(NOTE_EDITOR, element, {
      path: 'Notes/Example.md',
    })
    await vi.waitFor(() => expect(element.textContent).toBe('Body of Notes/Example.md'))
  })

  it('holds the note of the view in the store of the window until the view is disposed', async () => {
    const store = createNoteStore()
    const { createCaller } = createHost(true, store)
    const element = document.createElement('div')

    const view = createCaller(['vault:read', 'vault:write']).host.ui.mountView(
      NOTE_EDITOR,
      element,
      { path: 'Notes/Example.md' },
    )
    const [id] = store.opened
    view.dispose()
    await settle()

    expect(store.opened).toStrictEqual([id])
    expect(store.closed).toStrictEqual([id])
    expect(element.textContent).toBe('')
  })

  it('gives two views of one note two entries of the store', () => {
    const store = createNoteStore()
    const { createCaller } = createHost(true, store)
    const caller = createCaller(['vault:read', 'vault:write'])

    caller.host.ui.mountView(NOTE_EDITOR, document.createElement('div'), { path: 'a.md' })
    caller.host.ui.mountView(NOTE_EDITOR, document.createElement('div'), { path: 'a.md' })

    expect(new Set(store.opened).size).toBe(2)
  })

  it('refuses to mount the note editor in a window that keeps no store of notes', async () => {
    const { createCaller } = createHost(true, undefined)
    const element = document.createElement('div')

    expect(() =>
      createCaller(['vault:read', 'vault:write']).host.ui.mountView(NOTE_EDITOR, element, {
        path: 'Notes/Example.md',
      }),
    ).toThrow(/no store of notes/)
    await settle()

    expect(element.textContent).toBe('')
  })

  it('mounts the conversation view for a plugin without vault:read', async () => {
    const { opened, createCaller } = createHost()
    const element = document.createElement('div')

    expect(() =>
      createCaller([]).host.ui.mountView(CONVERSATION, element, { connections: STUB_CONNECTIONS }),
    ).not.toThrow()
    await settle()

    expect(element.textContent).toBe('conversation')
    expect(opened).toStrictEqual([])
  })
})
