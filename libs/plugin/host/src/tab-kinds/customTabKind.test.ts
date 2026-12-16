import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { ReportedError } from '@numen/result'
import { createPluginStyles } from '../styles'
import {
  createCustomTabKind as createKindOver,
  createReaderTabKind as createReaderKindOver,
  pickCustomTabParts,
} from './customTabKind'
import { getReaderKindId } from './tabKinds'
import { renderPaneContent } from './pane/pluginView'
import type { PluginContext, TabKindRegistration } from '@numen/plugin-sdk'
import { STUB_COMPONENT } from '../testing/stubComponent'
import { createTestHostDeps, type TestHostDeps } from '../testing/hostDeps'

const styles = createPluginStyles()

const NO_HOST = createTestHostDeps({
  target: 'desktop.editor',
  registerKind: () => () => undefined,
})

const createReaderTabKind = (
  pluginId: string,
  registration: Parameters<typeof createReaderKindOver>[1],
  extensions: readonly string[] = [],
) => createReaderKindOver(pluginId, registration, { styles, extensions })

const createCustomTabKind = (
  pluginId: string,
  registration: Parameters<typeof createKindOver>[1],
  deps?: Partial<Parameters<typeof createKindOver>[2]>,
) => createKindOver(pluginId, registration, { ...NO_HOST, styles, ...deps })

const createPluginPaneWrapper = (pluginId: string, component: TabKindRegistration['component']) =>
  createCustomTabKind(pluginId, pickCustomTabParts({ kind: 'test.kind', component })).pane

/** The deps of a custom tab kind written flat, with the context of its plugin and whether it edits notes. */
type FlatTabKindDeps = TestHostDeps & {
  readonly getContext?: () => PluginContext | undefined
  readonly isNoteEditor?: boolean
}

const createFlatCustomTabKind = (
  pluginId: string,
  registration: TabKindRegistration,
  deps?: FlatTabKindDeps,
) =>
  createCustomTabKind(
    pluginId,
    pickCustomTabParts(registration),
    deps && {
      ...createTestHostDeps(deps),
      ...(deps.getContext ? { getContext: deps.getContext } : {}),
      ...(deps.isNoteEditor ? { isNoteEditor: true } : {}),
    },
  )

describe('createPluginPaneWrapper', () => {
  it('unwraps es module default export and forwards normalized props', async () => {
    const InnerComponent = defineComponent({
      name: 'InnerComponent',
      props: {
        path: { type: String, default: '' },
        state: { type: null, default: null },
      },
      setup(props) {
        return () =>
          h('div', { class: 'inner-component' }, [h('span', { class: 'prop-path' }, props.path)])
      },
    })

    const esModule = { default: InnerComponent }
    const Wrapper = createPluginPaneWrapper('test.plugin', esModule)
    const wrapper = mount(Wrapper, {
      props: {
        state: { path: 'notes/meeting.md' },
      },
    })
    await wrapper.vm.$nextTick()

    const root = wrapper.element.shadowRoot ?? wrapper.element
    expect(root.querySelector('.inner-component')).not.toBeNull()
    expect(root.querySelector('.prop-path')?.textContent).toBe('notes/meeting.md')
  })

  it('reads the path of a tab from the member path alone', async () => {
    const InnerComponent = defineComponent({
      props: { path: { type: String, default: 'none' } },
      setup: (props) => () => h('span', { class: 'prop-path' }, props.path),
    })
    const Wrapper = createPluginPaneWrapper('test.plugin', InnerComponent)
    const wrapper = mount(Wrapper, {
      props: { state: { file: 'a.md', at: 'b.md' } },
    })
    await wrapper.vm.$nextTick()

    const root = wrapper.element.shadowRoot ?? wrapper.element
    expect(root.querySelector('.prop-path')?.textContent).toBe('none')
  })

  it('handles async component loaders', async () => {
    const LoadedComponent = defineComponent({
      name: 'LoadedComponent',
      setup() {
        return () => h('div', { class: 'loaded-async' }, 'async ready')
      },
    })

    const asyncLoader = () => Promise.resolve(LoadedComponent)
    const Wrapper = createPluginPaneWrapper('async.plugin', asyncLoader)
    const wrapper = mount(Wrapper, {
      props: {
        state: { path: 'notes/async.md' },
      },
    })

    await new Promise((resolve) => setTimeout(resolve, 0))
    await wrapper.vm.$nextTick()

    const root = wrapper.element.shadowRoot ?? wrapper.element
    expect(root.textContent).toContain('async ready')
  })
})

describe('createReaderTabKind', () => {
  it('prefixes a reader id with reader: once', () => {
    expect(getReaderKindId('epub')).toBe('reader:epub')
    expect(getReaderKindId('reader:epub')).toBe('reader:epub')
  })

  it('computes dynamic title and book target for epub reader', () => {
    const readerKind = createReaderTabKind('md.numen.readers.epub', {
      id: 'reader-epub',
      component: STUB_COMPONENT,
      title: 'EPUB Reader',
    })

    const openState = readerKind.open('books/alice.epub', 'tab') as {
      path: string
      file: string
      title: string
    }
    expect(openState.path).toBe('books/alice.epub')
    expect(openState.file).toBe('books/alice.epub')
    expect(openState.title).toBe('alice.epub')

    const fallbackTitle = readerKind.getTitle!({ path: 'books/alice.epub' })
    expect(fallbackTitle).toBe('alice.epub')

    const dynamicStringTitle = readerKind.getTitle!({
      path: 'books/alice.epub',
      title: 'Alice in Wonderland',
    })
    expect(dynamicStringTitle).toBe('Alice in Wonderland')

    const dynamicRefTitle = readerKind.getTitle!({
      path: 'books/alice.epub',
      title: ref('Through the Looking-Glass'),
    })
    expect(dynamicRefTitle).toBe('Through the Looking-Glass')

    const target = readerKind.address?.getTarget!({
      path: 'books/alice.epub',
      title: 'Alice in Wonderland',
    })
    expect(target).toEqual({
      file: 'books/alice.epub',
      path: 'books/alice.epub',
      title: 'Alice in Wonderland',
    })
  })

  it('accepts the files of the extensions the reader declares, and no other', () => {
    const readerKind = createReaderTabKind(
      'md.example.reader',
      { id: 'reader-pdf', component: STUB_COMPONENT, title: 'PDF Reader' },
      ['.pdf', 'djvu'],
    )
    const accepts = readerKind.address?.accepts

    expect(accepts?.('Library/Field Guide.pdf')).toBe(true)
    expect(accepts?.('Library/Atlas.DJVU')).toBe(true)
    expect(accepts?.('Notes/Field Guide.md')).toBe(false)
    expect(accepts?.('Library/pdf')).toBe(false)
    expect(accepts?.('Library/.pdf')).toBe(false)
  })
})

describe('the note tab kind', () => {
  it('accepts note paths and no other file', () => {
    const accepts = createFlatCustomTabKind('md.numen.notes', {
      kind: 'note',
      component: STUB_COMPONENT,
    }).address?.accepts

    expect(accepts?.('Notes/Harbor.md')).toBe(true)
    expect(accepts?.('Library/Field Guide.pdf')).toBe(false)
  })

  it('takes what the registration declares it accepts', () => {
    const accepts = createFlatCustomTabKind('md.example.outline', {
      kind: 'outline',
      component: STUB_COMPONENT,
      accepts: (path) => path.endsWith('.opml'),
    }).address?.accepts

    expect(accepts?.('Plans/Harbor.opml')).toBe(true)
    expect(accepts?.('Notes/Harbor.md')).toBe(false)
  })
})

describe('createCustomTabKind', () => {
  it('computes note title and note target', () => {
    const customKind = createFlatCustomTabKind('md.numen.notes', {
      kind: 'note',
      component: STUB_COMPONENT,
      title: 'Markdown Note',
    })

    const openState = customKind.open('notes/ideas.md', 'tab') as {
      at: string
      path: string
      title: string
      note: { value: { path: string; body: string } }
      navigate: (next: string, title?: string) => void
    }
    expect(openState.path).toBe('notes/ideas.md')
    expect(openState.title).toBe('ideas')
    expect(openState.note.value).toEqual({ path: 'notes/ideas.md', body: '' })

    openState.navigate('.md')
    expect(openState.title).toBe('')
    expect(openState.note.value).toEqual({ path: '.md', body: '' })

    const initialTitle = customKind.getTitle!({ path: 'notes/ideas.md' })
    expect(initialTitle).toBe('ideas')

    const customTitle = customKind.getTitle!({
      path: 'notes/ideas.md',
      title: 'Brainstorming Session',
    })
    expect(customTitle).toBe('Brainstorming Session')

    const target = customKind.address?.getTarget!({
      path: 'notes/ideas.md',
      title: 'Brainstorming Session',
    })
    expect(target).toEqual({
      file: 'notes/ideas.md',
      path: 'notes/ideas.md',
      title: 'Brainstorming Session',
    })
  })

  it('populates note body from readNote dependency', async () => {
    let savedBody = ''
    const customKind = createFlatCustomTabKind(
      'md.numen.notes',
      {
        kind: 'note',
        component: STUB_COMPONENT,
        title: 'Markdown Note',
      },
      {
        target: 'desktop.editor',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        readNote: async (path: string) => (path === 'notes/test.md' ? '# Test Content' : undefined),
        writeNote: async (_path: string, body: string) => {
          savedBody = body
        },
      },
    )

    const openState = customKind.open('notes/test.md', 'tab') as {
      note: { value: { path: string; body: string } }
      body: { value: string }
      updateBody: (body: string) => void
      save: () => void
    }

    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(openState.note.value.body).toBe('# Test Content')
    expect(openState.body.value).toBe('# Test Content')

    openState.updateBody('# Updated Content')
    expect(openState.note.value.body).toBe('# Updated Content')
    expect(savedBody).toBe('# Updated Content')
  })
})

describe('createCustomTabKind (loading)', () => {
  const registration = { kind: 'note', component: STUB_COMPONENT, title: 'Markdown Note' }
  const createHost = (readNote?: (path: string) => Promise<string | undefined>) => ({
    target: 'desktop.editor',
    registerKind: () => vi.fn(),
    registerExtensionReader: () => vi.fn(),
    openTab: () => Promise.resolve(''),
    ...(readNote ? { readNote } : {}),
  })
  const open = (readNote?: (path: string) => Promise<string | undefined>) =>
    createFlatCustomTabKind('md.numen.notes', registration, createHost(readNote)).open(
      'notes/test.md',
      'tab',
    ) as { isLoading: { value: boolean } }

  it('is loading until the note has been read', async () => {
    const reads: ((body: string) => void)[] = []
    const state = open(() => new Promise<string>((resolve) => reads.push(resolve)))
    expect(state.isLoading.value).toBe(true)

    reads[0]?.('# Body')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.isLoading.value).toBe(false)
  })

  it('stops loading when the read fails', async () => {
    const state = open(() => Promise.reject(new ReportedError('unreachable')))
    expect(state.isLoading.value).toBe(true)

    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.isLoading.value).toBe(false)
  })

  it('is not loading when the host reads no notes', () => {
    expect(open().isLoading.value).toBe(false)
  })
})

describe('createCustomTabKind (failed writes)', () => {
  const host = (writeNote: (path: string, body: string) => Promise<void>) => ({
    target: 'desktop.editor',
    registerKind: () => vi.fn(),
    registerExtensionReader: () => vi.fn(),
    openTab: () => Promise.resolve(''),
    writeNote,
  })
  const open = (writeNote: (path: string, body: string) => Promise<void>) =>
    createFlatCustomTabKind(
      'md.numen.notes',
      { kind: 'note', component: STUB_COMPONENT, title: 'Markdown Note' },
      host(writeNote),
    ).open('notes/test.md', 'tab') as {
      errorMessage: { value: string }
      updateBody: (body: string) => void
      save: () => void
    }

  it('shows the message of a write that was rejected', async () => {
    const state = open(() => Promise.reject(new ReportedError('the note could not be written')))
    state.updateBody('edited')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('the note could not be written')
  })

  it('clears the message once a newer write succeeds', async () => {
    const answers = [Promise.reject(new ReportedError('unreachable')), Promise.resolve()]
    const state = open(() => answers.shift() ?? Promise.resolve())
    state.updateBody('one')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('unreachable')

    state.updateBody('two')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('')
  })

  it('keeps the message of a read when a write succeeds', async () => {
    const state = open(() => Promise.resolve())
    state.errorMessage.value = 'frontmatter unreadable'
    state.updateBody('one')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('frontmatter unreadable')
  })

  it('ignores the failure of a write that a newer write replaced', async () => {
    let fail: (reason: Error) => void = () => undefined
    const answers = [new Promise<void>((_, reject) => (fail = reject)), Promise.resolve()]
    const state = open(() => answers.shift() ?? Promise.resolve())
    state.updateBody('one')
    state.updateBody('two')
    fail(new ReportedError('stale'))
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('')
  })

  it('shows the message of a save that was rejected', async () => {
    const state = open(() => Promise.reject(new ReportedError('unreachable')))
    state.save()
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.errorMessage.value).toBe('unreachable')
  })
})

describe('createReaderTabKind (place)', () => {
  it('opens at the place saved before a restart and saves the place the reader shows', () => {
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: STUB_COMPONENT })

    const state = kind.open('a.bin', 'tab', { page: 4 }) as {
      selector: unknown
      savePlace: (place: unknown) => void
    }
    expect(state.selector).toEqual({ page: 4 })
    expect(kind.address?.getState?.(state)).toEqual({ page: 4 })

    state.savePlace({ page: 9 })
    expect(kind.address?.getState?.(state)).toEqual({ page: 9 })
  })

  it('opens a new tab at no place and saves none', () => {
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: STUB_COMPONENT })

    const state = kind.open('a.bin', 'tab')

    expect((state as { selector: unknown }).selector).toBeNull()
    expect(kind.address?.getState?.(state)).toBeUndefined()
  })

  it('reports to the open tabs the last place the reader reports', () => {
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: STUB_COMPONENT })
    const state = kind.open('library/Wading Birds.pdf', 'tab') as {
      reportPlace: (place: string) => void
    }

    state.reportPlace('{"page":7,"pageCount":12}')
    state.reportPlace('{"page":8,"pageCount":12}')

    expect(kind.address?.getOpenTab?.(state)).toStrictEqual({
      path: 'library/Wading Birds.pdf',
      place: '{"page":8,"pageCount":12}',
    })
  })

  it('leaves the place out of the open tab while the reader has reported none', () => {
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: STUB_COMPONENT })

    const state = kind.open('library/Wading Birds.pdf', 'tab', { page: 4 })

    expect(kind.address?.getOpenTab?.(state)).toStrictEqual({ path: 'library/Wading Birds.pdf' })
  })

  it('keeps the place it saves for a restart apart from the place it reports', () => {
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: STUB_COMPONENT })
    const state = kind.open('talks/Heron Talk.mp3', 'tab') as {
      savePlace: (place: unknown) => void
      reportPlace: (place: string) => void
    }

    state.savePlace({ t: [66.5, 70] })
    expect(kind.address?.getOpenTab?.(state)).toStrictEqual({ path: 'talks/Heron Talk.mp3' })

    state.reportPlace('{"positionSeconds":66.5}')
    expect(kind.address?.getState?.(state)).toEqual({ t: [66.5, 70] })
    expect(kind.address?.getOpenTab?.(state)).toStrictEqual({
      path: 'talks/Heron Talk.mp3',
      place: '{"positionSeconds":66.5}',
    })
  })

  it('carries the icon the reader registers', () => {
    const icon = { name: 'Icon' }
    const kind = createReaderTabKind('viewer-plugin', {
      id: 'viewer',
      component: STUB_COMPONENT,
      icon,
    })

    expect(kind.display?.icon).toBe(icon)
  })

  it('omits title from top-level VNode props so it never leaks as a native HTML tooltip', () => {
    const FakeReader = { name: 'FakeReader', render: () => null }
    const kind = createReaderTabKind('viewer-plugin', { id: 'viewer', component: FakeReader })
    const state = kind.open('audio/730707BG.LON.mp3', 'tab')
    const nodes = renderPaneContent({
      pluginId: 'viewer-plugin',
      styles,
      component: FakeReader,
      state,
      shadowRoot: null,
      containerClass: 'reader-pane',
    }) as unknown[]
    const wrapperVNode = nodes[2] as { children?: Array<{ props?: Record<string, unknown> }> }
    const childProps = wrapperVNode.children?.[0]?.props ?? {}
    expect(childProps.path).toBe('audio/730707BG.LON.mp3')
    expect(childProps.pluginId).toBe('viewer-plugin')
    expect(childProps.title).toBeUndefined()
    expect((childProps.state as { title?: string })?.title).toBe('730707BG.LON.mp3')
  })
})
