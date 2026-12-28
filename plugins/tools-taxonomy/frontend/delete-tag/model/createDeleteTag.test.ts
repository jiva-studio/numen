import { afterEach, describe, expect, it } from 'vitest'
import { createApi, type Api, type CommandNote } from '@numen/plugin-sdk'
import { setLanguage } from '@numen/ui'
import { createDeleteTag } from './createDeleteTag'

const NOTE: CommandNote = {
  path: '',
  title: '',
  type: 'note',
  isFolder: false,
  others: [],
  tab: '',
}

interface Call {
  readonly method: string
  readonly body: unknown
}

const createFakeApi = (
  map: Record<string, readonly string[]>,
  written: readonly { path: string; tags: readonly string[]; error?: string }[] = [],
) => {
  const calls: Call[] = []
  const api = {
    call: async (method: string, body: unknown) => {
      calls.push({ method, body })
      if (method === 'GetTagMap') return { ok: true, value: { tags: map } }
      return { ok: true, value: { notes: written } }
    },
  } as unknown as Api
  return { api, calls }
}

const MAP = {
  'a.md': ['Port', 'Sea'],
  'b.md': ['port', 'Sea/Deep'],
  'c.md': ['Quay'],
}

afterEach(() => {
  setLanguage('en')
})

describe('the command Delete tag', () => {
  it('lists each tag once with the number of notes that have it', async () => {
    const { api } = createFakeApi(MAP)

    const items = await createDeleteTag({ api }).listItems?.(NOTE)

    expect(items).toStrictEqual([
      { id: 'Port', title: 'Port', detail: '2 notes' },
      { id: 'Quay', title: 'Quay', detail: '1 note' },
      { id: 'Sea', title: 'Sea', detail: '1 note' },
      { id: 'Sea/Deep', title: 'Sea/Deep', detail: '1 note' },
    ])
  })

  it('shows the number of notes in the open list in Russian when the language changes to Russian', async () => {
    const { api } = createFakeApi({
      'a.md': ['Port', 'Quay', 'Sea'],
      'b.md': ['Quay', 'Sea'],
      'c.md': ['Sea'],
      'd.md': ['Sea'],
      'e.md': ['Sea'],
    })
    const items = await createDeleteTag({ api }).listItems(NOTE)

    setLanguage('ru')

    expect(items.map((one) => one.detail)).toStrictEqual(['1 заметка', '2 заметки', '5 заметок'])
  })

  it('removes the tag from every note that has it in one write', async () => {
    const written = [
      { path: 'a.md', tags: ['Sea'] },
      { path: 'b.md', tags: ['Sea/Deep'] },
    ]
    const { api, calls } = createFakeApi(MAP, written)
    const changes: Record<string, readonly string[]>[] = []

    await createDeleteTag({ api, setTags: (changed) => changes.push(changed) }).handler(
      NOTE,
      'Port',
    )

    expect(calls.at(-1)).toStrictEqual({
      method: 'SetTags',
      body: { paths: ['a.md', 'b.md'], toggles: ['Port'] },
    })
    expect(changes).toStrictEqual([{ 'a.md': ['Sea'], 'b.md': ['Sea/Deep'] }])
  })

  it('writes nothing for a tag no note has', async () => {
    const { api, calls } = createFakeApi(MAP)

    await createDeleteTag({ api }).handler(NOTE, 'Gone')

    expect(calls.map((one) => one.method)).toStrictEqual(['GetTagMap'])
  })

  it('fails with the reason of a note that could not be written', async () => {
    const { api } = createFakeApi(MAP, [
      { path: 'a.md', tags: ['Sea'] },
      { path: 'b.md', tags: ['port'], error: 'error.fileLocked' },
    ])

    await expect(createDeleteTag({ api }).handler(NOTE, 'Port')).rejects.toThrow(
      'b.md: another program holds the file',
    )
  })

  it('prefers the spelling from the earliest sorted path, drops blank tags, and deduplicates per note', async () => {
    const { api } = createFakeApi({
      'z.md': ['port'],
      'a.md': ['', '   ', '#', 'Port', 'port'],
    })

    const items = await createDeleteTag({ api }).listItems(NOTE)

    expect(items).toStrictEqual([{ id: 'Port', title: 'Port', detail: '2 notes' }])
  })

  it('does nothing when handler is invoked without an itemId', async () => {
    const { api, calls } = createFakeApi(MAP)

    await createDeleteTag({ api }).handler(NOTE, '')
    await createDeleteTag({ api }).handler(NOTE, undefined)

    expect(calls).toStrictEqual([])
  })

  it('throws the text of the code when GetTagMap or SetTags fails and closes beginWrite on write failure', async () => {
    const failRead = createApi('md.numen.tools.taxonomy', {
      origin: 'http://window',
      fetch: async () =>
        new Response(JSON.stringify({ code: 'internal', message: 'read failed' }), {
          status: 500,
          headers: { 'Content-Type': 'application/json' },
        }),
    })
    await expect(createDeleteTag({ api: failRead }).listItems(NOTE)).rejects.toThrow(
      'internal error',
    )

    const finished: (Record<string, readonly string[]> | undefined)[] = []
    const failWrite = createApi('md.numen.tools.taxonomy', {
      origin: 'http://window',
      fetch: async (url) =>
        String(url).endsWith('/GetTagMap')
          ? new Response(JSON.stringify({ tags: MAP }), {
              headers: { 'Content-Type': 'application/json' },
            })
          : new Response(JSON.stringify({ code: 'internal', message: 'write failed' }), {
              status: 500,
              headers: { 'Content-Type': 'application/json' },
            }),
    })

    await expect(
      createDeleteTag({
        api: failWrite,
        beginWrite: () => (changed) => finished.push(changed),
      }).handler(NOTE, 'Port'),
    ).rejects.toThrow('internal error')
    expect(finished).toStrictEqual([undefined])
  })

  it('commits only successful notes through beginWrite instead of setTags and joins multiple note errors', async () => {
    const { api } = createFakeApi(MAP, [
      { path: 'a.md', tags: ['Sea'] },
      { path: 'b.md', tags: ['port'], error: 'error.fileLocked' },
      { path: 'c.md', tags: ['port'], error: 'error.readOnly' },
    ])
    const setTagsCalls: Record<string, readonly string[]>[] = []
    const finishCalls: (Record<string, readonly string[]> | undefined)[] = []

    await expect(
      createDeleteTag({
        api,
        setTags: (changed) => setTagsCalls.push(changed),
        beginWrite: () => (changed) => finishCalls.push(changed),
      }).handler(NOTE, 'Port'),
    ).rejects.toThrow(
      'b.md: another program holds the file; c.md: this vault is read only',
    )

    expect(finishCalls).toStrictEqual([{ 'a.md': ['Sea'] }])
    expect(setTagsCalls).toStrictEqual([])
  })
})
