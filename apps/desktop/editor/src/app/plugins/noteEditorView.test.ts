/**
 * A note edited through the view of the note-editor capability is held in the window's store of
 * open notes, as a note tab is: the window writes it when it quits, reports what it could not
 * write, and pauses on a file changed on disk until the person keeps their text or takes the file.
 * The store, the quit and the plugin host are the window's own; only the core is answered.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, type PropType } from 'vue'
import { FLUSH_RESULT } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
import {
  createPluginHost,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
} from '@numen/plugin-loader'
import { NOTE_EDITOR, type NoteEditorContext, type NoteTabState } from '@numen/plugin-sdk'
import { asFailure, asValue } from '@numen/result'
import { createNoteEditors } from '@/features/file-conflict'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { createNoteAnswers } from '@/testing/noteCore'
import { createTestTabs } from '@/testing/tabs'
import { createMessageLog } from '@/shared/model/notices/messages'

const stat = (body: string): string => `1:0: 1 at:${body}`

const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((resolve) => setTimeout(resolve, 0))
}

/** The vault on disk, the quit of the core, and what the window reported to it. */
function createCore() {
  const files = new Map<string, string>()
  const reported: number[] = []
  let requestQuit: () => void = () => undefined
  const isQuitRequested = new Promise<void>((resolve) => (requestQuit = resolve))
  const api = createAnsweredApi({
    ...createNoteAnswers({
      read: async (path) => {
        const body = files.get(path)
        return body === undefined ? asFailure('notFound') : asValue({ body, at: stat(body) })
      },
      write: async (path, body, observed) => {
        const onDisk = files.get(path)
        if (observed && onDisk !== undefined && onDisk !== observed.prose) {
          return asFailure('changed')
        }
        files.set(path, body)
        return asValue({ body: '', at: stat(body) })
      },
    }),
    windowService: {
      watchWindowClose: async function* (_request, context) {
        await isQuitRequested
        yield { token: 'quit-1', isFlushRequired: true }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
      reportPendingWork: async ({ result }) => {
        reported.push(result)
        return {}
      },
    },
  })
  return { api, files, reported, requestQuit }
}

let closeWindow: () => void = () => undefined

afterEach(() => closeWindow())

/** The window with the notes plugin's view of the note-editor capability, mounted by another plugin. */
function openNoteEditorView(path: string, core: ReturnType<typeof createCore>) {
  const editors = createNoteEditors({
    api: {
      notes: core.api.vault.note,
      noteMaking: { createNote: core.api.vault.note.createNote, relations: core.api.vault.relations },
      quit: core.api.window.quit,
    },
    log: createMessageLog(),
    windowTabs: createTestTabs(),
  })
  const quit = editors.fileFlush.start()
  closeWindow = () => {
    editors.close()
    quit.catch(() => undefined)
  }
  const host = createPluginHost({
    window: { ...NO_WINDOW, target: 'desktop.editor' },
    plugins: NO_PLUGINS,
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind: () => () => undefined, getNoteBuffer: () => editors.notes },
    tabs: NO_TABS,
    slots: NO_SLOTS,
    vault: NO_VAULT,
    work: NO_WORK,
  })
  const shown: NoteTabState[] = []
  host.lifecycle
    .createContext(
      'md.numen.notes',
      createMockManifest('md.numen.notes', {
        permissions: ['vault:read', 'vault:write'],
        viewCapabilities: [NOTE_EDITOR],
      }),
    )
    .plugin.register.view({
      capability: NOTE_EDITOR,
      component: defineComponent({
        props: {
          context: { type: Object as PropType<NoteEditorContext>, required: true },
          state: { type: Object as PropType<NoteTabState>, required: true },
        },
        setup(props) {
          shown.push(props.state)
          return () => h('p', props.state.body.value)
        },
      }),
    })
  const element = document.createElement('div')
  host.lifecycle
    .createContext(
      'md.numen.journal',
      createMockManifest('md.numen.journal', { permissions: ['vault:read', 'vault:write'] }),
    )
    .host.ui.mountView(NOTE_EDITOR, element, { path })
  const state = shown[0]
  if (!state) throw new Error('the view was not drawn')
  return { state, element, editors }
}

describe('a note edited through the note-editor view', () => {
  it('shows the note the window read from disk', async () => {
    const core = createCore()
    core.files.set('Journal/Harbor.md', 'Boats at the pier.')
    const { element } = openNoteEditorView('Journal/Harbor.md', core)

    await settle()

    expect(element.textContent).toBe('Boats at the pier.')
  })

  it('is written when the window quits before typing settles', async () => {
    const core = createCore()
    core.files.set('Journal/Harbor.md', 'Boats at the pier.')
    const { state } = openNoteEditorView('Journal/Harbor.md', core)
    await settle()

    state.updateBody('Boats out at sea.')
    core.requestQuit()
    await vi.waitFor(() => expect(core.reported).toStrictEqual([FLUSH_RESULT.WRITTEN]))

    expect(core.files.get('Journal/Harbor.md')).toBe('Boats out at sea.')
  })

  it('is reported unsaved at quit while its file changed on disk under the typed text', async () => {
    const core = createCore()
    core.files.set('Journal/Harbor.md', 'Boats at the pier.')
    const { state, editors } = openNoteEditorView('Journal/Harbor.md', core)
    await settle()
    core.files.set('Journal/Harbor.md', 'Written by another program.')
    state.updateBody('Boats out at sea.')
    state.save()
    await settle()

    core.requestQuit()
    await vi.waitFor(() => expect(core.reported).toStrictEqual([FLUSH_RESULT.UNSAVED]))

    expect(editors.fileFlush.conflicts.value).toHaveLength(1)
    expect(core.files.get('Journal/Harbor.md')).toBe('Written by another program.')
  })

  it('pauses on a file changed on disk and writes the typed text on keep-mine', async () => {
    const core = createCore()
    core.files.set('Journal/Harbor.md', 'Boats at the pier.')
    const { state } = openNoteEditorView('Journal/Harbor.md', core)
    await settle()
    core.files.set('Journal/Harbor.md', 'Written by another program.')

    state.updateBody('Boats out at sea.')
    state.save()
    await settle()
    expect(state.fileConflict?.value).toBe('stale')
    expect(core.files.get('Journal/Harbor.md')).toBe('Written by another program.')

    state.keepMine?.()
    await settle()

    expect(core.files.get('Journal/Harbor.md')).toBe('Boats out at sea.')
    expect(state.fileConflict?.value).toBeNull()
  })

  it('pauses on a file changed on disk and shows the file on take-file', async () => {
    const core = createCore()
    core.files.set('Journal/Harbor.md', 'Boats at the pier.')
    const { state, element } = openNoteEditorView('Journal/Harbor.md', core)
    await settle()
    core.files.set('Journal/Harbor.md', 'Written by another program.')
    state.updateBody('Boats out at sea.')
    state.save()
    await settle()

    state.takeFile?.()
    await settle()

    expect(state.fileConflict?.value).toBeNull()
    expect(element.textContent).toBe('Written by another program.')
    expect(core.files.get('Journal/Harbor.md')).toBe('Written by another program.')
  })
})
