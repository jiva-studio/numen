/**
 * A note edited through the view of the note-editor capability is held in the window's store of
 * open notes, as a note tab is, so the window writes it when it quits.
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
  type NoteTabState,
} from '@numen/plugin-host'
import { createNoteEditors } from './createNoteEditors'
import { createAnsweredApi } from '@/testing/coreAnswers'
import { createNoteAnswers, createNoteFiles } from '@/testing/noteCore'
import { createTestTabs } from '@/testing/tabs'
import { createMessageLog } from '@/shared/model/notices/messages'

const NOTE_EDITOR = 'note-editor'

const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((resolve) => setTimeout(resolve, 0))
}

function createCore() {
  const { core, files } = createNoteFiles()
  const reported: number[] = []
  let requestQuit: () => void = () => undefined
  const isQuitRequested = new Promise<void>((resolve) => (requestQuit = resolve))
  const api = createAnsweredApi({
    ...createNoteAnswers(core),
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

function openNoteEditorView(path: string, core: ReturnType<typeof createCore>) {
  const editors = createNoteEditors({
    api: {
      notes: core.api.vault.note,
      noteMaking: {
        createNote: core.api.vault.note.createNote,
        relations: core.api.vault.relations,
      },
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
    window: { ...NO_WINDOW, target: 'desktop.notes' },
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
    .plugin.register.addView({
      capability: NOTE_EDITOR,
      component: defineComponent({
        props: {
          context: { type: Object as PropType<{ readonly path: string }>, required: true },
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
  return { state, element }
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
})
