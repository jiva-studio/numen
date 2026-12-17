/**
 * What the note calls send to the core and what they make of its answers. The core's side of the
 * wire is a stand-in for `fetch`, which answers in the protocol's JSON encoding.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { NOTE_ERROR_CODE, createBearerTransport } from '@numen/core-client'
import { formatErrorCodeMessage } from '@numen/result'
import { createMobileClients } from '@/shared/api/clients'
import { createNoteApi, createOpeningPathReader } from './notes'

/** The file a note was read from, as the wire writes it. */
const FILE = { path: 'Kept.md', size: '10', mtime: '7' }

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
})

describe('createNoteApi.readNote', () => {
  it('returns the prose and the file stamp', async () => {
    const { api, requests } = answerWith({ body: 'One line.\n', fileStat: FILE })

    expect(await api.readNote('Kept.md')).toStrictEqual({
      ok: true,
      value: { prose: 'One line.\n', stamp: { path: 'Kept.md', size: 10n, mtime: 7n } },
    })
    expect(requests).toStrictEqual([{ path: 'Kept.md' }])
  })

  it('formats a note error code as a message', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.NOT_FOUND })

    const answer = await api.readNote('Gone.md')

    expect(answer).toStrictEqual({
      ok: false,
      error: formatErrorCodeMessage(NOTE_ERROR_CODE.NOT_FOUND),
    })
    expect(answer.ok ? '' : answer.error).not.toMatch(/\d/)
  })
})

describe('createNoteApi.writeNote', () => {
  it('sends the prose with the read baseline', async () => {
    const { api, requests } = answerWith({})

    const answer = await api.writeNote('Kept.md', 'Two lines.\n', {
      prose: 'One line.\n',
      stamp: { path: 'Kept.md', size: 10n, mtime: 7n },
    })

    expect(answer).toStrictEqual({ ok: true, value: null })
    expect(requests).toStrictEqual([
      {
        path: 'Kept.md',
        body: 'Two lines.\n',
        baseline: { prose: 'One line.\n', fileStat: FILE },
      },
    ])
  })

  it('omits baseline when null', async () => {
    const { api, requests } = answerWith({})

    await api.writeNote('Kept.md', 'Two lines.\n', null)

    expect(requests).toStrictEqual([{ path: 'Kept.md', body: 'Two lines.\n' }])
  })

  it('formats a write conflict error code as a message', async () => {
    const { api } = answerWith({ error: NOTE_ERROR_CODE.CONFLICT })

    expect(await api.writeNote('Kept.md', 'Two lines.\n', null)).toStrictEqual({
      ok: false,
      error: formatErrorCodeMessage(NOTE_ERROR_CODE.CONFLICT),
    })
  })
})
