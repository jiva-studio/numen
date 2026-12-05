import { describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { createPluginStyles } from '../styles'
import { createMockManifest } from '@numen/core-client/testing'
import { createBufferedNoteState, isNoteEditorKind } from './customTabBuffer'
import { createCustomTabKind as createKindOver, pickCustomTabParts } from './customTabKind'
import type { PluginContext, TabKindRegistration } from '@numen/plugin-sdk'
import type { NoteBuffer } from './noteHost'
import { STUB_COMPONENT } from '../testing/stubComponent'
import { createTestHostDeps, type TestHostDeps } from '../testing/hostDeps'

const styles = createPluginStyles()

const NO_HOST = createTestHostDeps({
  target: 'desktop.editor',
  registerKind: () => () => undefined,
})

const createCustomTabKind = (
  pluginId: string,
  registration: Parameters<typeof createKindOver>[1],
  deps?: Partial<Parameters<typeof createKindOver>[2]>,
) => createKindOver(pluginId, registration, { ...NO_HOST, styles, ...deps })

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

describe('createBufferedNoteState', () => {
  function createMockBuffer() {
    const noteRef = ref({ path: 'notes/buf.md', body: 'initial', state: 'loading' })
    const errRef = ref('')
    const buffer: NoteBuffer = {
      open: vi.fn(),
      close: vi.fn(async () => true),
      reload: vi.fn(),
      flushPending: vi.fn(async () => undefined),
      getOpenNote: vi.fn(() => noteRef.value),
      getErrorMessage: vi.fn(() => errRef.value),
      setBody: vi.fn(),
      save: vi.fn(),
      keep: vi.fn(),
      take: vi.fn(),
    }
    return { buffer, noteRef, errRef }
  }

  it('reveals the requested line once the note is read and the editor is attached', async () => {
    const { buffer, noteRef } = createMockBuffer()
    const scope = effectScope()
    const state = scope.run(() =>
      createBufferedNoteState(
        { targetPath: 'notes/buf.md', id: 'tab-buf', buffer },
        { pluginId: 'md.numen.notes' },
      ),
    )!
    const reveal = vi.fn(() => true)

    state.revealLine(9)
    const bufMeasure = vi.fn()
    state.measure()
    state.attachEditor({ reveal, measure: bufMeasure })
    state.measure()
    expect(bufMeasure).toHaveBeenCalledOnce()
    await new Promise((r) => setTimeout(r, 0))
    expect(reveal).not.toHaveBeenCalled()

    noteRef.value = { path: 'notes/buf.md', body: 'text', state: 'ready' }
    await new Promise((r) => setTimeout(r, 0))

    expect(reveal).toHaveBeenCalledExactlyOnceWith(9)
  })

  it('stays on its note when the store keeps the text of a stale tab', async () => {
    const { buffer, noteRef } = createMockBuffer()
    noteRef.value = { path: 'notes/Entropy.md', body: 'mine', state: 'stale' }
    const scope = effectScope()
    const state = scope.run(() =>
      createBufferedNoteState(
        { targetPath: 'notes/Entropy.md', id: 'tab-entropy', buffer },
        { pluginId: 'md.numen.notes', title: 'Entropy (draft)' },
      ),
    )!

    state.navigate('notes/Enthalpy.md', 'Enthalpy')
    await new Promise((r) => setTimeout(r, 0))

    expect(buffer.reload).toHaveBeenCalledWith('tab-entropy', 'notes/Enthalpy.md')
    expect(state).toMatchObject({
      at: 'notes/Entropy.md',
      path: 'notes/Entropy.md',
      title: 'Entropy (draft)',
    })
    expect(state.fileConflict.value).toBe('stale')
    scope.stop()
  })

  it('binds note tab state, wikilinks, link following, navigation, and scope disposal', async () => {
    const { buffer, noteRef, errRef } = createMockBuffer()
    const findNotes = vi.fn(async (q: string) =>
      q
        ? [
            { title: 'Alpha Note', path: 'notes/alpha.md' },
            { title: 'Beta', path: 'notes/beta.md' },
          ]
        : [],
    )
    const getHeadings = vi.fn(
      async (paths: readonly string[]) => new Map([[paths[0]!, [{ text: 'H1' }, { text: 'H2' }]]]),
    )
    const openFile = vi.fn()
    const resolveLink = vi.fn(async (_from: string, addr: string) =>
      addr === 'missing' ? '' : `notes/${addr}.md`,
    )

    const customKind = createFlatCustomTabKind(
      'md.numen.notes',
      { kind: 'note', component: STUB_COMPONENT, title: 'Note' },
      {
        target: 'desktop.editor',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        getNoteBuffer: () => buffer,
        isNoteEditor: true,
        getNotes: () => ({ findNotes, getHeadings }) as never,
        getWorkspace: () => ({ files: { open: openFile } }) as never,
        resolveLink,
      },
    )

    const scope = effectScope()
    const state = scope.run(() => customKind.open('notes/buf.md', 'tab-buf')) as ReturnType<
      typeof createBufferedNoteState
    >

    expect(buffer.open).toHaveBeenCalledWith('tab-buf', 'notes/buf.md')
    expect(state.at).toBe('notes/buf.md')
    expect(state.path).toBe('notes/buf.md')
    expect(state.pluginId).toBe('md.numen.notes')
    expect(state.title).toBe('buf')
    expect(state.body.value).toBe('initial')
    expect(state.note.value).toEqual({ path: 'notes/buf.md', body: 'initial' })
    expect(state.isLoading.value).toBe(true)
    expect(state.fileConflict.value).toBeNull()

    noteRef.value = { path: '', body: 'updated', state: 'stale' }
    errRef.value = 'conflict err'
    await new Promise((r) => setTimeout(r, 0))
    expect(state.path).toBe('notes/buf.md')
    expect(state.title).toBe('buf')
    expect(state.note.value).toEqual({ path: 'notes/buf.md', body: 'updated' })
    expect(state.isLoading.value).toBe(false)
    expect(state.fileConflict.value).toBe('stale')
    expect(state.errorMessage.value).toBe('conflict err')

    noteRef.value = { path: 'notes/buf.md', body: 'gone body', state: 'gone' }
    await new Promise((r) => setTimeout(r, 0))
    expect(state.fileConflict.value).toBe('gone')

    state.keepMine()
    expect(buffer.keep).toHaveBeenCalledWith('tab-buf')
    state.takeFile()
    expect(buffer.take).toHaveBeenCalledWith('tab-buf')
    state.updateBody('new text')
    expect(buffer.setBody).toHaveBeenCalledWith('tab-buf', 'new text')
    state.save()
    expect(buffer.save).toHaveBeenCalledWith('tab-buf')

    // Wikilinks search and headings
    expect(await state.wikilinks.search('al')).toEqual([
      { title: 'Alpha Note', type: 'note' },
      { title: 'Beta', type: 'note' },
    ])
    expect(findNotes).toHaveBeenCalledWith('al', 20)

    expect(await state.wikilinks.headings('alpha note')).toEqual(['H1', 'H2'])
    expect(findNotes).toHaveBeenCalledWith('alpha note', 5)
    expect(getHeadings).toHaveBeenCalledWith(['notes/alpha.md'])

    expect(await state.wikilinks.headings('nonexistent')).toEqual([])
    expect(await state.wikilinks.headings('')).toEqual(['H1', 'H2'])
    expect(getHeadings).toHaveBeenCalledWith(['notes/buf.md'])

    // Follow link
    state.followLink('target')
    state.followLink('missing')
    await new Promise((r) => setTimeout(r, 0))
    expect(resolveLink).toHaveBeenCalledWith('notes/buf.md', 'target')
    expect(openFile).toHaveBeenCalledTimes(1)
    expect(openFile).toHaveBeenCalledWith('notes/target.md', { placement: 'split' })

    // Navigate
    state.navigate('')
    state.navigate('notes/buf.md')
    expect(buffer.flushPending).not.toHaveBeenCalled()

    vi.mocked(buffer.flushPending).mockRejectedValueOnce(new Error('flush fail'))
    vi.mocked(buffer.reload).mockRejectedValueOnce(new Error('reload fail'))
    state.navigate('notes/next.md', 'Custom Next')
    expect(state.path).toBe('notes/next.md')
    expect(state.at).toBe('notes/next.md')
    expect(state.title).toBe('Custom Next')
    await new Promise((r) => setTimeout(r, 0))
    expect(buffer.flushPending).toHaveBeenCalledWith('tab-buf')
    expect(buffer.reload).toHaveBeenCalledWith('tab-buf', 'notes/next.md')

    state.navigate('notes/third.md')
    expect(state.title).toBe('third')

    // Watcher follows renamed file in buffer, and does not reset custom title when path is unchanged
    state.navigate('notes/renamed.md', 'Custom Renamed Title')
    noteRef.value = { path: 'notes/renamed.md', body: 'same-path', state: 'ready' }
    await new Promise((r) => setTimeout(r, 0))
    expect(state.title).toBe('Custom Renamed Title')

    noteRef.value = { path: 'notes/moved.md', body: 'moved', state: 'ready' }
    await new Promise((r) => setTimeout(r, 0))
    expect(state.path).toBe('notes/moved.md')
    expect(state.at).toBe('notes/moved.md')
    expect(state.title).toBe('moved')

    vi.mocked(buffer.close).mockRejectedValueOnce(new Error('close fail'))
    scope.stop()
    expect(buffer.close).toHaveBeenCalledWith('tab-buf')

    // A kind the manifest does not declare as the note editor opens no note buffer, whatever its name
    vi.mocked(buffer.open).mockClear()
    const nonNoteWithBuffer = createFlatCustomTabKind(
      'p',
      { kind: 'note', component: STUB_COMPONENT },
      {
        target: 'desktop.editor',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        getNoteBuffer: () => buffer,
      },
    )
    nonNoteWithBuffer.open('notes/x.md', 'tab-x')
    expect(buffer.open).not.toHaveBeenCalled()

    const noteEditorWithoutBuffer = createFlatCustomTabKind(
      'p',
      { kind: 'note', component: STUB_COMPONENT },
      {
        target: 'desktop.editor',
        registerKind: () => vi.fn(),
        registerExtensionReader: () => vi.fn(),
        openTab: async () => '',
        isNoteEditor: true,
      },
    )
    expect((noteEditorWithoutBuffer.open('notes/x.md', 'tab-x') as { path: string }).path).toBe(
      'notes/x.md',
    )

    expect(isNoteEditorKind(undefined, 'note')).toBe(false)
    expect(isNoteEditorKind({ ...createMockManifest('p'), contributes: undefined }, 'note')).toBe(
      false,
    )
    const noteEditorManifest = createMockManifest('p', { tabKinds: ['deck', 'note'] })
    expect(isNoteEditorKind(noteEditorManifest, 'note')).toBe(false)
    if (noteEditorManifest.contributes?.tabKinds[1]) {
      noteEditorManifest.contributes.tabKinds[1].isNoteEditor = true
    }
    expect(isNoteEditorKind(noteEditorManifest, 'deck')).toBe(false)
    expect(isNoteEditorKind(noteEditorManifest, 'note')).toBe(true)
    expect(isNoteEditorKind(noteEditorManifest, 'missing')).toBe(false)

    // Fallbacks when deps/notes/workspace are missing
    const bareState = createBufferedNoteState(
      { targetPath: 'notes/bare.md', id: 'bare', buffer },
      { pluginId: 'p', title: 'Explicit Title' },
    )
    expect(bareState.title).toBe('Explicit Title')
    expect(await bareState.wikilinks.search('q')).toEqual([])
    expect(await bareState.wikilinks.headings('q')).toEqual([])
    expect(() => bareState.followLink('addr')).not.toThrow()

    const depsWithoutNotesOrWorkspace = createBufferedNoteState(
      { targetPath: 'notes/nonotes.md', id: 'nonotes', buffer },
      {
        pluginId: 'p',
        deps: createTestHostDeps({
          target: 'desktop.editor',
          registerKind: () => vi.fn(),
          registerExtensionReader: () => vi.fn(),
          openTab: async () => '',
          resolveLink: vi.fn(async () => 'a.md'),
        }),
      },
    )
    expect(await depsWithoutNotesOrWorkspace.wikilinks.search('q')).toEqual([])
    expect(await depsWithoutNotesOrWorkspace.wikilinks.headings('q')).toEqual([])
    depsWithoutNotesOrWorkspace.followLink('addr')

    const resolveWhenNoWorkspace = vi.fn(async () => 'a.md')
    const emptyMapState = createBufferedNoteState(
      { targetPath: '', id: 'empty', buffer },
      {
        pluginId: 'p',
        deps: createTestHostDeps({
          target: 'desktop.editor',
          registerKind: () => vi.fn(),
          registerExtensionReader: () => vi.fn(),
          openTab: async () => '',
          getNotes: () => undefined,
          getWorkspace: () => undefined,
          resolveLink: resolveWhenNoWorkspace,
        }),
      },
    )
    expect(await emptyMapState.wikilinks.search('q')).toEqual([])
    expect(await emptyMapState.wikilinks.headings('')).toEqual([])
    emptyMapState.followLink('addr')
    expect(resolveWhenNoWorkspace).not.toHaveBeenCalled()

    const undefFindNotesState = createBufferedNoteState(
      { targetPath: '', id: 'undef-find', buffer },
      {
        pluginId: 'p',
        deps: createTestHostDeps({
          target: 'desktop.editor',
          registerKind: () => vi.fn(),
          registerExtensionReader: () => vi.fn(),
          openTab: async () => '',
          getNotes: () =>
            ({
              findNotes: async () => undefined,
              getHeadings: async () => new Map(),
            }) as never,
        }),
      },
    )
    expect(await undefFindNotesState.wikilinks.search('q')).toEqual([])
    expect(await undefFindNotesState.wikilinks.headings('')).toEqual([])

    const unmappedHeadingsState = createBufferedNoteState(
      { targetPath: 'notes/unmapped.md', id: 'unmapped', buffer },
      {
        pluginId: 'p',
        deps: createTestHostDeps({
          target: 'desktop.editor',
          registerKind: () => vi.fn(),
          registerExtensionReader: () => vi.fn(),
          openTab: async () => '',
          getNotes: () =>
            ({
              findNotes: async () => [],
              getHeadings: async () => new Map(),
            }) as never,
          getWorkspace: () => ({ files: { open: openFile } }) as never,
          resolveLink: () => Promise.reject(new Error('resolve fail')),
        }),
      },
    )
    expect(await unmappedHeadingsState.wikilinks.headings('')).toEqual([])
    expect(() => unmappedHeadingsState.followLink('addr')).not.toThrow()
  })
})
