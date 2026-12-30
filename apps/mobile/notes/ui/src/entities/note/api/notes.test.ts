/**
 * What the note calls send to the core and what they make of its answers. The core's side of the
 * wire is a stand-in for `fetch`, which answers in the protocol's JSON encoding.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { NOTE_ERROR_CODE, createBearerTransport } from '@numen/core-client'
import { formatErrorCodeMessage } from '@numen/result'
import { createMobileClients } from '@/shared/api/clients'
import { createNoteApi, createOpeningPathReader } from './notes'

/** The file a note was read from, as the wire writes it. */
const FILE = { path: 'Kept.md', size: '10', mtime: '7', hash: 'f1' }

function answerWith(answer: object) {
  const requests: unknown[] = []
  vi.stubGlobal('fetch', async (_input: unknown, init?: RequestInit) => {
    requests.push(JSON.parse(new TextDecoder().decode(init?.body as Uint8Array)))
    return new Response(JSON.stringify(answer), {
      headers: { 'content-type': 'application/json' },
    })
  })
  const clients = createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken'))
  const api = createNoteApi(clients.notes)
  return { api, requests }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('createNoteApi.getOpeningPath', () => {
  it('returns the path of the opening note', async () => {
    const { api, requests } = answerWith({ note: { path: 'Physics.md' } })

    expect(await api.getOpeningPath()).toBe('Physics.md')
    expect(requests).toStrictEqual([{}])
  })

  it('returns null when the vault has no opening note', async () => {
    const { api } = answerWith({})

    expect(await api.getOpeningPath()).toBeNull()
  })
})

describe('createOpeningPathReader', () => {
  it('reads the path of the note the vault opens with', async () => {
    const { api } = answerWith({ note: { path: 'Physics.md' } })

    expect(await createOpeningPathReader(api)()).toBe('Physics.md')
  })

  it('reads the empty path for a vault with no opening note', async () => {
    const { api } = answerWith({})

    expect(await createOpeningPathReader(api)()).toBe('')
  })

  it('takes the note read as the focus while the focus names no note', async () => {
    const { api } = answerWith({ note: { path: 'Physics.md' } })
    const focus = ref<string | null>('')

    await createOpeningPathReader(api, focus)()

    expect(focus.value).toBe('Physics.md')
  })

  it('keeps the note in focus', async () => {
    const { api } = answerWith({ note: { path: 'Physics.md' } })
    const focus = ref<string | null>('Optics.md')

    await createOpeningPathReader(api, focus)()

    expect(focus.value).toBe('Optics.md')
  })
})

describe('createNoteApi.readNote', () => {
  it('returns the prose and the file stamp', async () => {
    const { api, requests } = answerWith({ body: 'One line.\n', fileStat: FILE })

    expect(await api.readNote('Kept.md')).toStrictEqual({
      ok: true,
      value: { prose: 'One line.\n', stamp: { path: 'Kept.md', size: 10n, mtime: 7n, hash: 'f1' } },
    })
    expect(requests).toStrictEqual([{ path: 'Kept.md' }])
  })

  it('formats a note error code as a message', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.UNREADABLE })

    const answer = await api.readNote('Torn.md')

    expect(answer).toStrictEqual({
      ok: false,
      error: 'its frontmatter cannot be read',
    })
    expect(answer.ok ? '' : answer.error).not.toMatch(/\d/)
  })

  it('says that the vault does not have the note', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.NOT_FOUND })

    expect(await api.readNote('Gone.md')).toStrictEqual({
      ok: false,
      error: 'it is not in the vault',
      isMissing: true,
    })
  })
})

describe('createNoteApi.writeNote', () => {
  it('sends the prose with the read baseline and returns the file written', async () => {
    const { api, requests } = answerWith({ fileStat: { ...FILE, hash: 'f2' } })

    const answer = await api.writeNote('Kept.md', 'Two lines.\n', {
      prose: 'One line.\n',
      stamp: { path: 'Kept.md', size: 10n, mtime: 7n, hash: 'f1' },
    })

    expect(answer).toStrictEqual({
      ok: true,
      value: { path: 'Kept.md', size: 10n, mtime: 7n, hash: 'f2' },
    })
    expect(requests).toStrictEqual([
      {
        path: 'Kept.md',
        body: 'Two lines.\n',
        baseline: { prose: 'One line.\n', fileStat: FILE },
        isOtherVersionKept: true,
      },
    ])
  })

  it('omits baseline when null', async () => {
    const { api, requests } = answerWith({})

    await api.writeNote('Kept.md', 'Two lines.\n', null)

    expect(requests).toStrictEqual([
      { path: 'Kept.md', body: 'Two lines.\n', isOtherVersionKept: true },
    ])
  })

  it('says that the vault does not have the note', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.NOT_FOUND })

    expect(await api.writeNote('Gone.md', 'Two lines.\n', null)).toStrictEqual({
      ok: false,
      error: 'it is not in the vault',
      isMissing: true,
    })
  })

  it('formats a write conflict error code as a message', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.CONFLICT })

    expect(await api.writeNote('Kept.md', 'Two lines.\n', null)).toStrictEqual({
      ok: false,
      error: 'it was changed outside Numen',
    })
  })
})

describe('createNoteApi.findNotePaths', () => {
  it('returns the path of each address that reaches a note', async () => {
    const { api, requests } = answerWith({
      links: [
        { raw: '[[note://01PEAS]]', address: 'note://01PEAS', text: 'note://01PEAS' },
        { raw: '[[note://01GONE]]', address: 'note://01GONE', text: 'note://01GONE' },
      ],
      resolvedAddresses: [{ address: 'note://01PEAS', path: 'Beds/Peas.md' }],
    })

    expect(await api.findNotePaths(['note://01PEAS', 'note://01GONE'])).toStrictEqual(
      new Map([['note://01PEAS', 'Beds/Peas.md']]),
    )
    expect(requests).toStrictEqual([{ text: '[[note://01PEAS]]\n[[note://01GONE]]' }])
  })
})

describe('createNoteApi.createNote', () => {
  it('makes the note at the top of the vault and returns where it is filed', async () => {
    const { api, requests } = answerWith({ path: 'Tomatoes.md' })

    expect(await api.createNote('Tomatoes')).toStrictEqual({ ok: true, value: 'Tomatoes.md' })
    expect(requests).toStrictEqual([{ title: 'Tomatoes' }])
  })

  it('says why the core made no note', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.ALREADY_EXISTS })

    expect(await api.createNote('Tomatoes')).toStrictEqual({
      ok: false,
      error: formatErrorCodeMessage(NOTE_ERROR_CODE.ALREADY_EXISTS),
    })
  })

  it('fails when the core names no file', async () => {
    const { api } = answerWith({})

    const answer = await api.createNote('Tomatoes')

    expect(answer.ok).toBe(false)
    expect(answer.ok ? '' : answer.error).not.toBe('')
  })
})

describe('createNoteApi.createRelatedNote', () => {
  it.each([
    ['parent', 'ROLE_PARENT'],
    ['child', 'ROLE_CHILD'],
    ['jump', 'ROLE_JUMP'],
  ] as const)('makes the %s of the note it is made from', async (role, wire) => {
    const { api, requests } = answerWith({ path: 'Seeds.md' })

    expect(await api.createRelatedNote('Garden.md', role, 'Seeds')).toStrictEqual({
      ok: true,
      value: 'Seeds.md',
    })
    expect(requests).toStrictEqual([{ from: 'Garden.md', role: wire, title: 'Seeds' }])
  })

  it('says why the core made no note, ahead of any path it names', async () => {
    const { api } = answerWith({ path: 'Seeds.md', error: NOTE_ERROR_CODE.INVALID_NAME })

    expect(await api.createRelatedNote('Garden.md', 'child', 'Se/eds')).toStrictEqual({
      ok: false,
      error: 'the name is not allowed',
    })
  })

  it('fails when every untitled name is taken', async () => {
    const { api } = answerWith({ isNameExhausted: true })

    expect(await api.createRelatedNote('Garden.md', 'jump', '')).toStrictEqual({
      ok: false,
      error: 'every untitled name is taken',
    })
  })
})
