/**
 * The command Set tags as the person meets it: the list the picker opens with, and what each toggle and
 * each new tag writes. The backend is the JSON the Go messages encode to, read from testdata/api.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApi, type CommandNote } from '@numen/plugin-sdk'
import {
  createMockNoticeHost,
  createMockPickerHost,
  type MockNoticeHost,
  type MockPickerHost,
} from '@numen/plugin-sdk/testing'
import { setLanguage } from '@numen/ui'
import { getTagColor } from '../../lib/color'
import { createSetTags } from './createSetTags'

const SERVICE = 'md.numen.tools.taxonomy'

const QUAY = 'notes/Quay.md'
const DOCK = 'notes/Dock.md'
const PIER = 'notes/Pier.md'

interface TagList {
  readonly tags: readonly { readonly tag: string; readonly count: number }[]
  readonly recent: readonly string[]
}

interface NoteTags {
  readonly path: string
  readonly tags: readonly string[]
  readonly error?: string
}

interface Sent {
  readonly method: string
  readonly body: unknown
}

const fixtures = import.meta.glob('../../../testdata/api/*.json', {
  eager: true,
  import: 'default',
}) as Record<string, unknown>

const readFixture = <T>(name: string): T => fixtures[`../../../testdata/api/${name}.json`] as T

const TAGS_BY_PATH: Readonly<Record<string, readonly string[]>> = {
  [QUAY]: ['Port', 'Sea'],
  [DOCK]: ['Port', 'Sea', 'Quay'],
}

const createNote = (path: string, others: readonly string[] = []): CommandNote => ({
  path,
  title: path,
  type: 'note',
  isFolder: false,
  others,
  tab: '',
})

const answerJson = (value: unknown): Response =>
  new Response(JSON.stringify(value), { headers: { 'Content-Type': 'application/json' } })

interface Opened {
  readonly picker: MockPickerHost
  readonly notices: MockNoticeHost
  readonly sent: Sent[]
  readonly writtenTags: Record<string, readonly string[]>[]
  readonly closed: Promise<void>
  readonly getState: (id: string) => string | undefined
}

interface Start {
  readonly note: CommandNote
  readonly list?: TagList
  readonly writes?: readonly (readonly NoteTags[])[]
}

const start = async ({ note, list, writes = [] }: Start): Promise<Opened> => {
  const sent: Sent[] = []
  const writtenTags: Record<string, readonly string[]>[] = []
  const answers = [...writes]
  const api = createApi(SERVICE, {
    origin: 'http://window',
    fetch: async (url, init) => {
      const method = String(url).split('/').pop() ?? ''
      sent.push({ method, body: JSON.parse(String(init?.body)) })
      if (method === 'GetTags') return answerJson(list ?? readFixture<TagList>('GetTags.response'))
      return answerJson({ notes: answers.shift() ?? [] })
    },
  })
  const picker = createMockPickerHost()
  const notices = createMockNoticeHost()
  const command = createSetTags({
    api,
    picker,
    notices,
    getTags: (path) => TAGS_BY_PATH[path] ?? [],
    setTags: (changed) => {
      writtenTags.push(changed)
    },
  })
  const closed = Promise.resolve(command.handler(note))
  await vi.waitFor(() => expect(picker.getOpened()).toBeDefined())
  return {
    picker,
    notices,
    sent,
    writtenTags,
    closed,
    getState: (id) => picker.getItems().find((one) => one.id === id)?.state,
  }
}

const close = async (opened: Opened): Promise<void> => {
  opened.picker.close()
  await opened.closed
}

const getColor = (tag: string): string => `var(--numen-tag-${getTagColor(tag)})`

const getWrites = (opened: Opened): Sent[] => opened.sent.filter((one) => one.method === 'SetTags')

afterEach(() => {
  setLanguage('en')
})

describe('the command Set tags', () => {
  it('is the command the manifest declares', () => {
    const command = createSetTags({
      api: createApi(SERVICE, { origin: 'http://window', fetch: async () => answerJson({}) }),
      picker: createMockPickerHost(),
      notices: createMockNoticeHost(),
      getTags: () => [],
    })

    expect(command.id).toBe('tags.set')
  })

  it('opens the list of the tags with a field that asks for a tag', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(opened.picker.getOpened()?.title).toBe('Tags')
    expect(opened.picker.getOpened()?.placeholder).toBe('Tag')
    await close(opened)
  })

  it('shows the title of the open list in Russian when the language changes to Russian', async () => {
    const opened = await start({ note: createNote(PIER) })

    setLanguage('ru')

    expect(opened.picker.getOpened()?.title).toBe('Теги')
    await close(opened)
  })

  it('lists every tag of the vault once', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(
      opened.picker
        .getItems()
        .map((one) => one.title)
        .sort(),
    ).toStrictEqual(['Port', 'Quay', 'Sea'])
    expect(opened.sent.filter((one) => one.method === 'GetTags')).toHaveLength(1)
    await close(opened)
  })

  it('gives every tag the colour its dot has in the file tree', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(opened.picker.getItems().map((one) => [one.title, one.color])).toStrictEqual(
      opened.picker.getItems().map((one) => [one.title, getColor(one.title)]),
    )
    expect(
      opened.picker.getItems().every((one) => /^var\(--numen-tag-[1-8]\)$/.test(one.color ?? '')),
    ).toBe(true)
    await close(opened)
  })

  it('shows the tags of the selected file as set and the other tags as unset', async () => {
    const opened = await start({ note: createNote(QUAY) })

    expect([
      opened.getState('Port'),
      opened.getState('Sea'),
      opened.getState('Quay'),
    ]).toStrictEqual(['set', 'set', 'unset'])
    await close(opened)
  })

  it('shows every tag as unset for a file that has none', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(opened.picker.getItems().map((one) => one.state)).toStrictEqual([
      'unset',
      'unset',
      'unset',
    ])
    await close(opened)
  })

  it('shows a tag that only some of the selected files have as mixed', async () => {
    const opened = await start({ note: createNote(QUAY, [PIER, DOCK]) })

    expect([
      opened.getState('Port'),
      opened.getState('Sea'),
      opened.getState('Quay'),
    ]).toStrictEqual(['mixed', 'mixed', 'mixed'])
    await close(opened)
  })

  it('shows a tag that every selected file has as set and one that only one has as mixed', async () => {
    const opened = await start({ note: createNote(QUAY, [DOCK]) })

    expect([
      opened.getState('Port'),
      opened.getState('Sea'),
      opened.getState('Quay'),
    ]).toStrictEqual(['set', 'set', 'mixed'])
    await close(opened)
  })

  it('offers the tags the backend gives as recent, the latest first', async () => {
    const opened = await start({
      note: createNote(PIER),
      list: { ...readFixture<TagList>('GetTags.response'), recent: ['Sea', 'Port'] },
    })

    expect(opened.picker.getOpened()?.recent).toStrictEqual(['Sea', 'Port'])
    await close(opened)
  })

  it('names the row that makes a tag from the text typed', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(opened.picker.getCreateTitle('Harbour')).toBe('Create Harbour')
    await close(opened)
  })

  it('colours the row that makes a tag with the colour the typed text will have', async () => {
    const opened = await start({ note: createNote(PIER) })

    expect(opened.picker.getOpened()?.getCreateColor?.('Harbour')).toBe(getColor('Harbour'))
    expect(opened.picker.getOpened()?.getCreateColor?.(' #harbour ')).toBe(getColor('Harbour'))
    await close(opened)
  })

  it('stays open until the person closes the list', async () => {
    let isDone = false
    const opened = await start({ note: createNote(PIER) })
    const done = opened.closed.then(() => {
      isDone = true
    })
    await Promise.resolve()

    expect(isDone).toBe(false)
    opened.picker.close()
    await done
    expect(isDone).toBe(true)
  })
})

describe('a tag toggled in the list', () => {
  it('is written to the file at once and shows as set', async () => {
    const opened = await start({
      note: createNote(PIER),
      writes: [[{ path: PIER, tags: ['Port'] }]],
    })

    await opened.picker.toggle('Port')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [PIER], toggles: ['Port'] },
    ])
    expect(opened.writtenTags).toStrictEqual([{ [PIER]: ['Port'] }])
    expect(opened.getState('Port')).toBe('set')
    await close(opened)
  })

  it('keeps the colour of the tag in the answer', async () => {
    const opened = await start({
      note: createNote(PIER),
      writes: [[{ path: PIER, tags: ['Port'] }]],
    })

    await opened.picker.toggle('Port')

    expect(opened.picker.getItems().find((one) => one.id === 'Port')?.color).toBe(getColor('Port'))
    await close(opened)
  })

  it('is cleared from the file when the file had it and shows as unset, the others stay', async () => {
    const opened = await start({
      note: createNote(DOCK),
      writes: [[{ path: DOCK, tags: ['Port', 'Quay'] }]],
    })

    await opened.picker.toggle('Sea')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [DOCK], toggles: ['Sea'] },
    ])
    expect([
      opened.getState('Port'),
      opened.getState('Sea'),
      opened.getState('Quay'),
    ]).toStrictEqual(['set', 'unset', 'set'])
    await close(opened)
  })

  it('is set on every selected file when it was mixed', async () => {
    const opened = await start({
      note: createNote(QUAY, [PIER]),
      writes: [
        [
          { path: QUAY, tags: ['Port', 'Sea'] },
          { path: PIER, tags: ['Port'] },
        ],
      ],
    })

    await opened.picker.toggle('Port')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [QUAY, PIER], toggles: ['Port'] },
    ])
    expect(opened.getState('Port')).toBe('set')
    await close(opened)
  })

  it('is cleared from every selected file when all had it', async () => {
    const opened = await start({
      note: createNote(QUAY, [DOCK]),
      writes: [
        [
          { path: QUAY, tags: ['Sea'] },
          { path: DOCK, tags: ['Sea', 'Quay'] },
        ],
      ],
    })

    await opened.picker.toggle('Port')

    expect(opened.getState('Port')).toBe('unset')
    await close(opened)
  })

  it('is written again for each toggle of the same tag in the open list', async () => {
    const opened = await start({
      note: createNote(PIER),
      writes: [[{ path: PIER, tags: ['Port'] }], [{ path: PIER, tags: [] }]],
    })

    await opened.picker.toggle('Port')
    const afterFirst = opened.getState('Port')
    await opened.picker.toggle('Port')

    expect([afterFirst, opened.getState('Port')]).toStrictEqual(['set', 'unset'])
    expect(getWrites(opened)).toHaveLength(2)
    await close(opened)
  })

  it('sets one tag and clears another in the same open list', async () => {
    const opened = await start({
      note: createNote(QUAY),
      writes: [[{ path: QUAY, tags: ['Sea', 'Quay'] }], [{ path: QUAY, tags: ['Quay'] }]],
    })

    await opened.picker.toggle('Port')
    await opened.picker.toggle('Sea')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [QUAY], toggles: ['Port'] },
      { paths: [QUAY], toggles: ['Sea'] },
    ])
    expect([opened.getState('Port'), opened.getState('Sea')]).toStrictEqual(['unset', 'unset'])
    await close(opened)
  })
})

describe('a tag made from the typed text', () => {
  it('is written to the file at once and shows as set', async () => {
    const opened = await start({
      note: createNote(PIER),
      writes: [[{ path: PIER, tags: ['Harbour'] }]],
    })

    await opened.picker.create('Harbour')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [PIER], toggles: ['Harbour'] },
    ])
    expect(opened.picker.getItems()).toContainEqual({
      id: 'Harbour',
      title: 'Harbour',
      state: 'set',
      color: getColor('Harbour'),
    })
    await close(opened)
  })

  it('is written to every selected file', async () => {
    const opened = await start({
      note: createNote(PIER, [QUAY]),
      writes: [
        [
          { path: PIER, tags: ['Harbour'] },
          { path: QUAY, tags: ['Port', 'Sea', 'Harbour'] },
        ],
      ],
    })

    await opened.picker.create('Harbour')

    expect(getWrites(opened).map((one) => one.body)).toStrictEqual([
      { paths: [PIER, QUAY], toggles: ['Harbour'] },
    ])
    await close(opened)
  })

  it('matches the canonical spelling returned by the backend or trims the typed text when absent', async () => {
    const opened = await start({
      note: createNote(PIER),
      writes: [[{ path: PIER, tags: ['Harbour'] }], [{ path: PIER, tags: [] }]],
    })

    await opened.picker.create(' #harbour ')
    expect(opened.picker.getItems()).toContainEqual({
      id: 'Harbour',
      title: 'Harbour',
      state: 'set',
      color: getColor('Harbour'),
    })

    await opened.picker.create('  Lagoon  ')
    expect(opened.picker.getItems()).toContainEqual({
      id: 'Lagoon',
      title: 'Lagoon',
      state: 'unset',
      color: getColor('Lagoon'),
    })
    await close(opened)
  })
})

describe('Set tags error handling and write ordering', () => {
  it('reports each failed note when creating a tag and shows the result for all selected notes', async () => {
    const opened = await start({
      note: createNote(PIER, [QUAY, DOCK]),
      writes: [
        [
          { path: PIER, tags: ['Harbour'] },
          { path: QUAY, tags: [], error: 'error.noteChanged' },
          { path: DOCK, tags: [], error: 'error.readOnly' },
        ],
      ],
    })

    await opened.picker.create('Harbour')

    expect(opened.getState('Harbour')).toBe('mixed')
    expect(opened.writtenTags).toStrictEqual([{ [PIER]: ['Harbour'] }])
    expect(opened.notices.getShown()).toStrictEqual([
      {
        text: `${QUAY}: not saved: the note changed on disk; ${DOCK}: this vault is read only`,
        severity: 'error',
      },
    ])
    await close(opened)
  })

  it('throws the text of the code when GetTags fails', async () => {
    const api = createApi(SERVICE, {
      origin: 'http://window',
      fetch: async () =>
        new Response(JSON.stringify({ code: 'internal', message: 'cannot list tags' }), {
          status: 500,
          headers: { 'Content-Type': 'application/json' },
        }),
    })
    const command = createSetTags({
      api,
      picker: createMockPickerHost(),
      notices: createMockNoticeHost(),
      getTags: () => [],
    })

    await expect(command.handler(createNote(PIER))).rejects.toThrow('internal error')
  })

  it('commits successful notes through beginWrite, skips errored notes, and tolerates missing setTags', async () => {
    const finishCalls: (Record<string, readonly string[]> | undefined)[] = []
    const setTagsCalls: Record<string, readonly string[]>[] = []
    const api = createApi(SERVICE, {
      origin: 'http://window',
      fetch: async (url) => {
        if (String(url).endsWith('/GetTags')) {
          return answerJson(readFixture<TagList>('GetTags.response'))
        }
        return answerJson({
          notes: [
            { path: QUAY, tags: ['Sea'] },
            { path: DOCK, tags: ['Sea'], error: 'error.fileLocked' },
          ],
        })
      },
    })
    const picker = createMockPickerHost()
    const notices = createMockNoticeHost()
    const command = createSetTags({
      api,
      picker,
      notices,
      getTags: (path) => TAGS_BY_PATH[path] ?? [],
      setTags: (changed) => setTagsCalls.push(changed),
      beginWrite: () => (changed) => finishCalls.push(changed),
    })
    const closed = Promise.resolve(command.handler(createNote(QUAY, [DOCK])))
    await vi.waitFor(() => expect(picker.getOpened()).toBeDefined())

    await picker.toggle('Port')

    expect(finishCalls).toStrictEqual([{ [QUAY]: ['Sea'] }])
    expect(setTagsCalls).toStrictEqual([])
    expect(picker.getItems().find((one) => one.id === 'Port')?.state).toBe('mixed')
    expect(notices.getShown()).toStrictEqual([
      { text: `${DOCK}: another program holds the file`, severity: 'error' },
    ])

    picker.close()
    await closed

    // Without beginWrite or setTags, toggle still succeeds.
    const pickerOnly = createMockPickerHost()
    const bareCommand = createSetTags({
      api,
      picker: pickerOnly,
      notices: createMockNoticeHost(),
      getTags: (path) => TAGS_BY_PATH[path] ?? [],
    })
    const bareClosed = Promise.resolve(bareCommand.handler(createNote(QUAY, [DOCK])))
    await vi.waitFor(() => expect(pickerOnly.getOpened()).toBeDefined())
    await pickerOnly.toggle('Port')
    pickerOnly.close()
    await bareClosed
  })

  it('discards failed writes and out-of-order older writes without overwriting newer state', async () => {
    const finishCalls: (Record<string, readonly string[]> | undefined)[] = []
    let tags: readonly string[] = []
    let resolveFirst!: (res: Response) => void
    let setCalls = 0
    const api = createApi(SERVICE, {
      origin: 'http://window',
      fetch: async (url) => {
        if (String(url).endsWith('/GetTags')) {
          return answerJson(readFixture<TagList>('GetTags.response'))
        }
        setCalls += 1
        if (setCalls === 1) {
          return new Promise<Response>((resolve) => {
            resolveFirst = resolve
          })
        }
        if (setCalls === 2) {
          return answerJson({ notes: [{ path: PIER, tags: ['Port', 'Sea'] }] })
        }
        return new Response(JSON.stringify({ code: 'internal', message: 'write failed' }), {
          status: 500,
          headers: { 'Content-Type': 'application/json' },
        })
      },
    })
    const picker = createMockPickerHost()
    const notices = createMockNoticeHost()
    const command = createSetTags({
      api,
      picker,
      notices,
      getTags: () => tags,
      beginWrite: () => (changed) => {
        finishCalls.push(changed)
        if (changed) tags = changed[PIER] ?? []
      },
    })
    const closed = Promise.resolve(command.handler(createNote(PIER)))
    await vi.waitFor(() => expect(picker.getOpened()).toBeDefined())

    const first = picker.toggle('Port')
    await picker.toggle('Sea')
    resolveFirst(answerJson({ notes: [{ path: PIER, tags: ['Port'] }] }))
    await first
    expect(notices.getShown()).toStrictEqual([])

    await picker.toggle('Port')
    await picker.create('Harbour')

    expect(finishCalls).toStrictEqual([
      { [PIER]: ['Port', 'Sea'] },
      undefined,
      undefined,
      undefined,
    ])
    expect(picker.getItems().find((one) => one.id === 'Port')?.state).toBe('set')
    expect(picker.getItems().find((one) => one.id === 'Harbour')?.state).toBe('unset')
    expect(notices.getShown()).toStrictEqual([
      { text: 'internal error', severity: 'error' },
      { text: 'internal error', severity: 'error' },
    ])
    picker.close()
    await closed
  })
})
