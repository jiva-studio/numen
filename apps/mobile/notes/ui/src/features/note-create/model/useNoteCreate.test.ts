/**
 * Making a note from a search over the real note calls, against a note service held in memory that files each note
 * at the top of the vault and refuses a name it already has.
 */
import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { NOTE_ERROR_CODE, NOTE_ROLE } from '@numen/core-client'
import { createCoreTransport, createLostConnection } from '@numen/core-client/testing'
import type { VaultFile } from '@/entities/file'
import { createNoteApi } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useNoteCreate } from './useNoteCreate'

const TOMATOES: VaultFile = {
  path: 'Beds/Tomatoes.md',
  title: 'Tomatoes',
  folder: 'Beds',
  kind: 'text',
  isNote: true,
  isAbsent: false,
}

function createNotes(options: { isLost?: boolean } = {}) {
  const made: { title: string; from?: string; role?: number }[] = []
  const transport = createCoreTransport({
    notes: {
      createNote: (request) => {
        if (options.isLost === true) throw createLostConnection('the core stopped')
        if (request.title === 'Taken') return { error: NOTE_ERROR_CODE.ALREADY_EXISTS }
        made.push({ title: request.title })
        return { path: `${request.title}.md` }
      },
      createRelatedNote: (request) => {
        made.push({ title: request.title, from: request.from, role: request.role })
        return { path: `${request.title}.md` }
      },
    },
  })
  return { notes: createNoteApi(createMobileClients(transport).notes), made }
}

function useCreate(focusPath = '', options: { isLost?: boolean } = {}) {
  const { notes, made } = createNotes(options)
  const query = ref('Seed trays')
  const focus = ref(focusPath)
  const created: { path: string; isToFocus: boolean }[] = []
  const failures: ActionFailure[] = []
  const scope = effectScope()
  const creating = scope.run(() =>
    useNoteCreate({
      notes,
      files: () => [TOMATOES],
      query: () => query.value,
      focus: () => focus.value,
      onCreated: (path, isToFocus) => created.push({ path, isToFocus }),
      onFailure: (failure) => failures.push(failure),
    }),
  )
  if (!creating) throw new Error('the scope ran nothing')
  return { creating, made, query, focus, created, failures }
}

describe('useNoteCreate', () => {
  it('offers the query as the title of the new note', () => {
    const { creating, query } = useCreate()
    expect(creating.title.value).toBe('Seed trays')

    query.value = 'tomatoes'

    expect(creating.title.value).toBe('')
  })

  it('makes a note on its own, and does not ask to focus it', async () => {
    const { creating, made, created } = useCreate('Beds/Tomatoes.md')

    creating.create()
    await flushPromises()

    expect(made).toStrictEqual([{ title: 'Seed trays' }])
    expect(created).toStrictEqual([{ path: 'Seed trays.md', isToFocus: false }])
  })

  it('makes a note on its own from the plex while nothing is in focus, and asks to focus it', async () => {
    const { creating, made, created } = useCreate()

    creating.start()
    await flushPromises()

    expect(creating.isChoosing.value).toBe(false)
    expect(made).toStrictEqual([{ title: 'Seed trays' }])
    expect(created).toStrictEqual([{ path: 'Seed trays.md', isToFocus: true }])
  })

  it('waits for the role of the new note while a note is in focus, then links it', async () => {
    const { creating, made, created } = useCreate('Beds/Tomatoes.md')

    creating.start()
    expect(creating.isChoosing.value).toBe(true)
    expect(made).toStrictEqual([])

    creating.choose('parent')
    await flushPromises()

    expect(creating.isChoosing.value).toBe(false)
    expect(made).toStrictEqual([
      { title: 'Seed trays', from: 'Beds/Tomatoes.md', role: NOTE_ROLE.PARENT },
    ])
    expect(created).toStrictEqual([{ path: 'Seed trays.md', isToFocus: false }])
  })

  it('makes the note with the title and focus of Create, whatever the query is when the role is chosen', async () => {
    const { creating, made, query } = useCreate('Beds/Tomatoes.md')
    creating.start()

    creating.choose('child')
    query.value = ''
    await flushPromises()

    expect(made).toStrictEqual([
      { title: 'Seed trays', from: 'Beds/Tomatoes.md', role: NOTE_ROLE.CHILD },
    ])
  })

  it.each([
    ['the query changes', 'query'],
    ['the focus goes', 'focus'],
  ] as const)(
    'drops the wait when %s, and makes no note on a later choice',
    async (_case, change) => {
      const { creating, made, query, focus } = useCreate('Beds/Tomatoes.md')
      creating.start()

      if (change === 'query') query.value = ''
      else focus.value = ''
      await nextTick()
      creating.choose('jump')
      await flushPromises()

      expect(creating.isChoosing.value).toBe(false)
      expect(made).toStrictEqual([])
    },
  )

  it('says why the core made no note', async () => {
    const { creating, query, created, failures } = useCreate()
    query.value = 'Taken'

    creating.create()
    await flushPromises()

    expect(created).toStrictEqual([])
    expect(failures).toStrictEqual([
      { title: 'Note “Taken” not created', reason: 'A file with this name exists' },
    ])
  })

  it('says why when the core cannot be reached', async () => {
    const { creating, created, failures } = useCreate('', { isLost: true })

    creating.create()
    await flushPromises()

    expect(created).toStrictEqual([])
    expect(failures).toStrictEqual([
      { title: 'Note “Seed trays” not created', reason: 'Numen is not responding' },
    ])
  })
})
