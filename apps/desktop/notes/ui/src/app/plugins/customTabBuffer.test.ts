import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { getWriteDelay } from '@numen/ui'
import { useOpenNotes, flattenOpenNotes } from '@/entities/note'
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

const openNotes = (core: Notes) => flattenOpenNotes(useOpenNotes(answerNotes(core)))

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

const wait = () => vi.advanceTimersByTimeAsync(getWriteDelay(0, 0))

interface BufferedState {
  readonly path: string
  readonly title: string
  readonly body: { readonly value: string }
  readonly fileConflict: { readonly value: string | null }
  updateBody(body: string): void
}

function openNoteTab(path: string) {
  const { core, files } = createNoteFiles()
  files.set(path, 'The tide turns at noon.')
  const notes = openNotes(core)
  const kind = createCustomTabKind(
    'md.numen.notes',
    pickCustomTabParts({ kind: 'note', component: blank, title: 'Note' }),
    {
      styles: createPluginStyles(),
      window: NO_WINDOW,
      kinds: { ...NO_KINDS, getNoteBuffer: () => notes },
      vault: NO_VAULT,
      isNoteEditor: true,
    },
  )
  const state = effectScope(true).run(() => kind.open(path, 'note:tab')) as unknown as BufferedState
  return { state, notes, files }
}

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
          pickCustomTabParts({ kind: 'note', component: blank, title: 'Note' }),
          {
            styles: createPluginStyles(),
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
