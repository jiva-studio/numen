import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { getWriteDelay } from '@numen/ui'
import {
  createCustomTabKind,
  createPluginStyles,
  pickCustomTabParts,
  NO_KINDS,
  NO_VAULT,
  NO_WINDOW,
} from '@numen/plugin-host'
import { blank } from '@/testing/stubs'
import { answerNotes, createNoteFiles, type NoteCore as Notes } from '@/testing/noteCore'
import { openTestNotes } from '@/testing/openNotes'

const openNotes = (core: Notes) => openTestNotes(answerNotes(core))

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

const wait = () => vi.advanceTimersByTimeAsync(getWriteDelay(0, 0))

interface BufferedState {
  readonly path: string
  readonly title: string
  readonly body: { readonly value: string }
  readonly fileConflict: { readonly value: string | null }
  readonly errorMessage: { readonly value: string }
  readonly hasUnsavedText: { readonly value: boolean }
  updateBody(body: string): void
  takeFile(): void
}

function openNoteTab(path: string, overrides: Partial<Notes> = {}) {
  const { core, files } = createNoteFiles(overrides)
  files.set(path, 'The tide turns at noon.')
  const notes = openNotes(core)
  const kind = createCustomTabKind(
    'md.numen.notes',
    pickCustomTabParts({ kind: 'note', component: blank }),
    {
      styles: createPluginStyles(),
      getKindTitle: () => 'Note',
      window: NO_WINDOW,
      kinds: { ...NO_KINDS, getNoteBuffer: () => notes },
      vault: NO_VAULT,
      isNoteEditor: true,
    },
  )
  const state = effectScope(true).run(() => kind.open(path, 'note:tab')) as unknown as BufferedState
  const requestClose = async () => {
    const answer = kind.events?.onClose?.(state, 'note:tab')
    await wait()
    return answer
  }
  const discard = () => kind.events?.onDiscard?.(state, 'note:tab')
  return { state, notes, files, requestClose, discard }
}

describe('a note tab the person closes', () => {
  it('writes what was typed just before', async () => {
    const { state, files, requestClose } = openNoteTab('notes/Tide.md')
    await wait()
    state.updateBody('The tide turns at dusk.')

    expect(await requestClose()).toBe(true)

    expect(files.get('notes/Tide.md')).toBe('The tide turns at dusk.')
  })

  it('stays with its text and the reason at every close while the vault does not answer', async () => {
    const { state, requestClose } = openNoteTab('notes/Tide.md', {
      write: () => Promise.reject(new Error('no transport')),
    })
    await wait()
    state.updateBody('The tide turns at dusk.')

    expect(await requestClose()).toBe(false)
    expect(await requestClose()).toBe(false)

    expect(state.body.value).toBe('The tide turns at dusk.')
    expect(state.errorMessage.value).not.toBe('')
    expect(state.hasUnsavedText.value).toBe(true)
  })

  it('closes with the text last saved after the person takes the file', async () => {
    const { state, files, requestClose } = openNoteTab('notes/Tide.md', {
      write: () => Promise.reject(new Error('no transport')),
    })
    await wait()
    state.updateBody('The tide turns at dusk.')
    await requestClose()

    state.takeFile()

    expect(state.body.value).toBe('The tide turns at noon.')
    expect(state.hasUnsavedText.value).toBe(false)
    expect(await requestClose()).toBe(true)
    expect(files.get('notes/Tide.md')).toBe('The tide turns at noon.')
  })

  it('writes nothing where its note was moved to the trash', async () => {
    const { state, notes, files, discard } = openNoteTab('notes/Tide.md')
    await wait()
    state.updateBody('The tide turns at dusk.')

    discard()
    await notes.flush()
    await wait()

    expect(files.get('notes/Tide.md')).toBe('The tide turns at noon.')
  })
})

describe('a note tab of the note kind', () => {
  it('shows the note read from the store and writes what is typed once typing settles', async () => {
    const { state, files } = openNoteTab('notes/Tide.md')
    await wait()
    expect(state.body.value).toBe('The tide turns at noon.')

    state.updateBody('The tide turns at dusk.')
    await wait()

    expect(files.get('notes/Tide.md')).toBe('The tide turns at dusk.')
  })

  it('follows its note to the name it is renamed to', async () => {
    const { state, notes, files } = openNoteTab('notes/Tide.md')
    await wait()

    files.set('notes/Ebb.md', files.get('notes/Tide.md') ?? '')
    files.delete('notes/Tide.md')
    notes.applyPathChanges(
      ['notes/Tide.md', 'notes/Ebb.md'],
      [{ from: 'notes/Tide.md', to: 'notes/Ebb.md' }],
    )
    await wait()

    expect(state.path).toBe('notes/Ebb.md')
    expect(state.title).toBe('Ebb')
    state.updateBody('Low water.')
    await wait()
    expect(files.get('notes/Ebb.md')).toBe('Low water.')
    expect(files.has('notes/Tide.md')).toBe(false)
  })
})

describe('note tab path after the store closes its note', () => {
  it.each(['dd.md', 'Books/x.md', 'notes/Мысли о приливе.md', 'notes/two words.md'])(
    'keeps the path %s that the open tabs save',
    async (path) => {
      const { state, notes } = openNoteTab(path)
      await wait()

      await notes.flush()
      await wait()

      expect(state.path).toBe(path)
      expect(state.title).toBe(path.split('/').pop()?.replace(/\.md$/, ''))
    },
  )
})

describe('note tab restored from the saved path', () => {
  it.each(['dd.md', 'Books/x.md', 'notes/Мысли о приливе.md', 'notes/two words.md'])(
    'reads %s again after the store let go of it, in two restarts',
    async (path) => {
      const first = openNoteTab(path)
      await wait()
      await first.notes.flush()
      await wait()
      const saved = (
        createCustomTabKind(
          'md.numen.notes',
          pickCustomTabParts({ kind: 'note', component: blank }),
          {
            styles: createPluginStyles(),
            getKindTitle: () => 'Note',
            window: NO_WINDOW,
            kinds: NO_KINDS,
            vault: NO_VAULT,
          },
        ).address?.getOpenTab?.(first.state) ?? { path: '' }
      ).path
      expect(saved).toBe(path)

      const second = openNoteTab(saved)
      await wait()

      expect(second.state.body.value).toBe('The tide turns at noon.')
      expect(second.state.fileConflict.value).toBeNull()
    },
  )
})
