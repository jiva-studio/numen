import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { createPluginStyles } from '../styles'
import {
  createCustomTabKind as createKindOver,
  createReaderTabKind as createReaderKindOver,
  pickCustomTabParts,
} from './customTabKind'
import type { PluginContext, ReaderHandle, TabKindRegistration } from '@numen/plugin-sdk'
import { STUB_COMPONENT } from '../testing/stubComponent'
import { createTestHostDeps, type TestHostDeps } from '../testing/hostDeps'

const styles = createPluginStyles()

const NO_HOST = createTestHostDeps({
  target: 'desktop.notes',
  registerKind: () => () => undefined,
})

const createReaderTabKind = (
  pluginId: string,
  registration: Parameters<typeof createReaderKindOver>[1],
  kindTitle = '',
) =>
  createReaderKindOver(pluginId, registration, {
    styles,
    extensions: [],
    getKindTitle: () => kindTitle,
  })

const createCustomTabKind = (
  pluginId: string,
  registration: Parameters<typeof createKindOver>[1],
  deps?: Partial<Parameters<typeof createKindOver>[2]>,
) => createKindOver(pluginId, registration, { ...NO_HOST, styles, getKindTitle: () => '', ...deps })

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

describe('createCustomTabKind (notes)', () => {
  it('navigates note tab in place and syncs path when shown', async () => {
    const syncPath = vi.fn(() => true)
    const writeCalls: Array<{ path: string; body: string }> = []
    const kind = createFlatCustomTabKind(
      'md.numen.notes',
      {
        kind: 'note',
        component: STUB_COMPONENT,
      },
      {
        target: 'desktop.notes',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        readNote: async (path: string) =>
          path === 'notes/first.md' ? '# First' : path === 'notes/second.md' ? '# Second' : '',
        writeNote: async (path: string, body: string) => {
          writeCalls.push({ path, body })
        },
        getWorkspace: (): any => ({ files: { syncPath } }),
      },
    )

    expect(typeof kind.address?.navigate).toBe('function')

    const state = kind.open('notes/first.md', 'note:notes/first.md') as {
      path: string
      at: string
      title: string
      body: { value: string }
      updateBody: (body: string) => void
    }
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.body.value).toBe('# First')
    expect(kind.getTitle!(state)).toBe('first')

    await kind.address?.navigate!(state, 'notes/second.md', 'Second Note')
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(state.path).toBe('notes/second.md')
    expect(state.at).toBe('notes/second.md')
    expect(kind.getTitle!(state)).toBe('Second Note')
    expect(state.body.value).toBe('# Second')

    state.updateBody('# Second Edited')
    expect(writeCalls).toEqual([{ path: 'notes/second.md', body: '# Second Edited' }])

    kind.display?.onShow!(state, 'note:notes/first.md')
    expect(syncPath).toHaveBeenCalledWith('note:notes/first.md', 'notes/second.md', 'Second Note')
  })

  it('covers reader and custom tab kind edge cases, action collisions, and in-flight navigation', async () => {
    const measure = vi.fn()
    const focusTab = vi.fn()

    const prefixedReader = createReaderTabKind('p', {
      id: 'reader:pdf',
      component: STUB_COMPONENT,
    })
    expect(prefixedReader.kind).toBe('reader:pdf')
    const emptyReaderTab = prefixedReader.open('', 't0')
    expect(prefixedReader.getTitle!(emptyReaderTab)).toBe('')
    expect(prefixedReader.address?.getTarget!(emptyReaderTab)).toStrictEqual({
      file: '',
      path: '',
      title: '',
    })
    expect(prefixedReader.address?.getOpenTab!(emptyReaderTab)).toStrictEqual({ path: '' })
    const readerTab = prefixedReader.open('a.pdf', 't1')
    expect(prefixedReader.address?.getOpenTab!(readerTab)).toStrictEqual({ path: 'a.pdf' })
    expect(prefixedReader.address?.getIdentity!('a.pdf')).toBe('a.pdf')
    expect(prefixedReader.address?.getState!(readerTab)).toBeUndefined()

    const middleReader = createReaderTabKind(
      'p',
      { id: 'my-reader:2', component: STUB_COMPONENT },
      'Fallback Reader',
    )
    expect(middleReader.kind).toBe('reader:my-reader:2')
    expect(middleReader.getTitle!(middleReader.open('', 't'))).toBe('Fallback Reader')
    expect(
      (middleReader.open('a.pdf', 't', ['array']) as { selector: unknown }).selector,
    ).toBeNull()
    expect((middleReader.open('a.pdf', 't', 'str') as { selector: unknown }).selector).toBeNull()

    prefixedReader.display?.onShow!(readerTab, 't1')
    ;(readerTab as { attachReader(reader: ReaderHandle): void }).attachReader({
      measure,
      focus: focusTab,
    })
    prefixedReader.display?.onShow!(readerTab, 't1')
    expect(measure).toHaveBeenCalledTimes(1)
    expect(focusTab).toHaveBeenCalledTimes(1)

    const syncPath = vi.fn()
    let resolveFirstRead: ((val: string) => void) | undefined

    const kindWithDispatch = createFlatCustomTabKind(
      'p',
      {
        kind: 'custom',
        component: STUB_COMPONENT,
      },
      {
        target: 'desktop.notes',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        getWorkspace: (): any => ({ files: { syncPath } }),
        readNote: (path: string) =>
          path === 'notes/slow.md'
            ? new Promise<string>((r) => {
                resolveFirstRead = r
              })
            : Promise.resolve('# Fast'),
      },
    )

    const st = kindWithDispatch.open('notes/slow.md', 't1') as Record<string, unknown>
    const customMeasure = vi.fn()
    ;(st.measure as () => void)()
    ;(st.attachEditor as (e: { measure: () => void }) => void)({ measure: customMeasure })
    ;(st.measure as () => void)()
    expect(customMeasure).toHaveBeenCalledOnce()
    // Save while loading & unedited is ignored
    const writeNote = vi.fn(async () => undefined)
    const kindSaveGuard = createFlatCustomTabKind(
      'p',
      { kind: 'note', component: STUB_COMPONENT },
      {
        target: 'desktop.notes',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        readNote: () => new Promise(() => undefined),
        writeNote,
      },
    )
    const loadingState = kindSaveGuard.open('notes/load.md', 't2') as {
      save: () => void
      updateBody: (b: string) => void
    }
    loadingState.save()
    expect(writeNote).not.toHaveBeenCalled()
    loadingState.updateBody('edited while loading')
    writeNote.mockClear()
    loadingState.save()
    expect(writeNote).toHaveBeenCalledWith('notes/load.md', 'edited while loading')

    // Navigating while slow.md read is in flight ignores slow.md resolution
    const navFn = st.navigate as (next: string, title?: string) => void
    ;(st.errorMessage as { value: string }).value = 'old error'
    navFn('')
    expect(st.path).toBe('notes/slow.md')
    expect((st.errorMessage as { value: string }).value).toBe('old error')
    navFn('notes/slow.md')
    expect(st.path).toBe('notes/slow.md')
    expect((st.errorMessage as { value: string }).value).toBe('old error')

    navFn('notes/fast.md')
    expect(st.path).toBe('notes/fast.md')
    expect(st.title).toBe('fast')
    expect((st.errorMessage as { value: string }).value).toBe('')
    expect((st.note as { value: { path: string; body: string } }).value).toEqual({
      path: 'notes/fast.md',
      body: '',
    })

    resolveFirstRead?.('# Stale Slow Body')
    await new Promise((r) => setTimeout(r, 0))
    expect((st.body as { value: string }).value).toBe('# Fast')

    // navigate hook ignores non-note paths
    const navSpy = vi.fn()
    await kindWithDispatch.address?.navigate!({ navigate: navSpy }, 'books/book.epub', 'Book')
    expect(navSpy).not.toHaveBeenCalled()
    await kindWithDispatch.address?.navigate!({ navigate: navSpy }, 'notes/a.md', 'A')
    expect(navSpy).toHaveBeenCalledWith('notes/a.md', 'A')

    // onShow measures the state and syncs its path
    const m1 = vi.fn()
    kindWithDispatch.display?.onShow!({ path: 'notes/no-id.md', title: '', measure: vi.fn() }, '')
    kindWithDispatch.display?.onShow!({ measure: m1, path: '', title: '' }, 't1')
    expect(m1).toHaveBeenCalledTimes(1)
    expect(syncPath).not.toHaveBeenCalled()

    const kindNoDeps = createFlatCustomTabKind('p', { kind: 'custom', component: STUB_COMPONENT })
    expect(() =>
      kindNoDeps.display?.onShow!({ path: 'notes/a.md', title: '', measure: vi.fn() }, 't1'),
    ).not.toThrow()
    const kindUndefWorkspace = createFlatCustomTabKind(
      'p',
      { kind: 'custom', component: STUB_COMPONENT },
      {
        target: 'desktop.notes',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        getWorkspace: () => undefined,
      },
    )
    expect(() =>
      kindUndefWorkspace.display?.onShow!(
        { path: 'notes/a.md', title: '', measure: vi.fn() },
        't1',
      ),
    ).not.toThrow()

    kindWithDispatch.display?.onShow!(
      { path: 'notes/at-only.md', title: 'At Title', measure: vi.fn() },
      't1',
    )
    expect(syncPath).toHaveBeenCalledWith('t1', 'notes/at-only.md', 'At Title')

    // getTitle, identity, getTarget, getOpenTab fallbacks
    expect(kindWithDispatch.getTitle!({ title: '', path: '' })).toBe('custom')
    expect(kindWithDispatch.getTitle!({ title: '', path: 'notes/from-at.md' })).toBe('from-at')
    expect(kindWithDispatch.address?.getIdentity!('notes/a.md')).toBe('notes/a.md')
    expect(kindWithDispatch.address?.getIdentity!('')).toBe('custom')
    expect(kindWithDispatch.address?.getTarget!({ title: '', path: '' })).toStrictEqual({
      title: 'custom',
    })
    expect(
      kindWithDispatch.address?.getTarget!({ title: '', path: 'notes/from-at.md' }),
    ).toStrictEqual({
      file: 'notes/from-at.md',
      path: 'notes/from-at.md',
      title: 'from-at',
    })
    expect(kindWithDispatch.address?.getOpenTab!({ path: 'notes/from-path.md' })).toStrictEqual({
      path: 'notes/from-path.md',
    })
  })
})

describe('the pane of a custom note tab', () => {
  it('keeps the refs of a tab state out of the props of its component', async () => {
    const messages: string[] = []
    const Probe = defineComponent({
      props: {
        errorMessage: { type: String, default: '' },
        state: { type: Object, default: null },
      },
      setup: (props) => () => {
        messages.push(props.errorMessage.trim())
        return h('span', 'note')
      },
    })
    const kind = createFlatCustomTabKind('p', { kind: 'custom', component: Probe })
    const state = kind.open('notes/a.md', 't1')
    const view = mount(kind.pane, { props: { state } })
    await view.vm.$nextTick()
    expect(view.element.shadowRoot?.textContent).toContain('note')
    expect(messages).toEqual([''])
  })
})
