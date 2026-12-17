/**
 * The active note editor tracks the currently selected path and ignores late failures from closed
 * notes, exercised through the real NoteApi over a stubbed transport.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, shallowRef, type ShallowRef } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { NOTE_ERROR_CODE, createBearerTransport } from '@numen/core-client'
import { formatErrorCodeMessage } from '@numen/result'
import { createNoteApi, type NoteApi } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import { useVault } from './useVault'

afterEach(() => {
  vi.unstubAllGlobals()
})

const createResponse = (body: object): Response =>
  new Response(JSON.stringify(body), { headers: { 'content-type': 'application/json' } })

const createNotes = (): NoteApi =>
  createNoteApi(createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken')).notes)

describe('useVault', () => {
  it('stays open when the read of a previously closed note fails', async () => {
    const reads: Array<(answer: Response) => void> = []
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => {
      const method = String(input instanceof Request ? input.url : input)
        .split('/')
        .pop()
      if (method !== 'ReadNote') return Promise.resolve(createResponse({}))
      return new Promise<Response>((resolve) => reads.push(resolve))
    })
    const notes = createNotes()
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault(() => notes)
          return () => h('div')
        },
      }),
    )
    await flushPromises()

    vault.editingPath.value = 'A.md'
    await flushPromises()
    vault.editingPath.value = null
    await flushPromises()
    vault.editingPath.value = 'B.md'
    await flushPromises()
    reads[0]?.(createResponse({ error: NOTE_ERROR_CODE.NOT_FOUND }))
    await flushPromises()

    expect(vault.editingPath.value).toBe('B.md')
    expect(vault.errorMessage.value).toBe('')

    wrapper.unmount()
  })

  it('reports an error and closes the active note when its own read fails', async () => {
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => {
      const method = String(input instanceof Request ? input.url : input)
        .split('/')
        .pop()
      if (method === 'ReadNote') {
        return Promise.resolve(createResponse({ error: NOTE_ERROR_CODE.NOT_FOUND }))
      }
      return Promise.resolve(createResponse({}))
    })
    const notes = createNotes()
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault(() => notes)
          return () => h('div')
        },
      }),
    )
    await flushPromises()

    vault.editingPath.value = 'Missing.md'
    await flushPromises()

    expect(vault.errorMessage.value).toBe(formatErrorCodeMessage(NOTE_ERROR_CODE.NOT_FOUND))
    expect(vault.editingPath.value).toBeNull()
    expect(vault.editor.value).toBeUndefined()

    wrapper.unmount()
  })

  it('creates no editor while the note client is null and clears it when editingPath is reset', async () => {
    vi.stubGlobal('fetch', () => Promise.resolve(createResponse({})))
    const notesRef = shallowRef<NoteApi | null>(null)
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault(() => notesRef.value)
          return () => h('div')
        },
      }),
    )

    vault.editingPath.value = 'Early.md'
    await Promise.resolve()
    expect(vault.editor.value).toBeUndefined()

    notesRef.value = createNotes()
    await flushPromises()
    vault.editingPath.value = 'A.md'
    await flushPromises()
    expect(vault.editor.value).toBeDefined()

    vault.editingPath.value = null
    await flushPromises()
    expect(vault.editor.value).toBeUndefined()

    wrapper.unmount()
  })
})

describe('useVault last note', () => {
  const answerByMethod = (answers: Record<string, object>) => {
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => {
      const method = String(input instanceof Request ? input.url : input)
        .split('/')
        .pop()
      return Promise.resolve(createResponse(answers[method ?? ''] ?? {}))
    })
  }

  const mountVault = () => {
    const notes = createNotes()
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault(() => notes)
          return () => h('div')
        },
      }),
    )
    return { wrapper, getVault: () => vault }
  }

  it('starts on the note the vault opens with', async () => {
    answerByMethod({ GetOpeningNote: { note: { path: 'Cooking.md' } }, ReadNote: { body: 'salt' } })
    const { wrapper, getVault } = mountVault()
    await flushPromises()

    expect(getVault().lastPath.value).toBe('Cooking.md')
    wrapper.unmount()
  })

  it('follows every note opened, and keeps the last one once it is closed', async () => {
    answerByMethod({ GetOpeningNote: { note: { path: 'Cooking.md' } }, ReadNote: { body: 'flour' } })
    const { wrapper, getVault } = mountVault()
    await flushPromises()

    getVault().editingPath.value = 'Bread.md'
    await flushPromises()
    expect(getVault().lastPath.value).toBe('Bread.md')

    getVault().editingPath.value = null
    await flushPromises()
    expect(getVault().lastPath.value).toBe('Bread.md')
    wrapper.unmount()
  })

  it('names no note in a vault without an opening note until one is opened', async () => {
    answerByMethod({})
    const { wrapper, getVault } = mountVault()
    await flushPromises()

    expect(getVault().lastPath.value).toBeNull()
    wrapper.unmount()
  })
})

describe('useVault reading the opening note', () => {
  /** Two clients of the core: the first answers its opening note when the test answers it, the second at once. */
  function answerTwoCores() {
    let answerFirst: (answer: Response) => void = () => undefined
    let failFirst: (why: Error) => void = () => undefined
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input)
      if (!url.endsWith('/GetOpeningNote')) return Promise.resolve(createResponse({}))
      if (url.startsWith('http://127.0.0.1:2/')) return Promise.resolve(createResponse({ note: { path: 'New.md' } }))
      return new Promise<Response>((resolve, reject) => {
        answerFirst = resolve
        failFirst = reject
      })
    })
    const first = createNoteApi(createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken')).notes)
    const second = createNoteApi(createMobileClients(createBearerTransport('http://127.0.0.1:2', 't0ken')).notes)
    return {
      first,
      second,
      answerFirst: (path: string) => answerFirst(createResponse({ note: { path } })),
      failFirst: () => failFirst(new TypeError('Failed to fetch')),
    }
  }

  function mountOn(notes: ShallowRef<NoteApi | null>) {
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault(() => notes.value)
          return () => h('div')
        },
      }),
    )
    return { wrapper, getVault: () => vault }
  }

  it('opens the note of the newer core when the older one answers last', async () => {
    const cores = answerTwoCores()
    const notes = shallowRef<NoteApi | null>(cores.first)
    const { wrapper, getVault } = mountOn(notes)
    await flushPromises()

    notes.value = cores.second
    await flushPromises()
    cores.answerFirst('Old.md')
    await flushPromises()

    expect(getVault().editingPath.value).toBe('New.md')
    wrapper.unmount()
  })

  it('says nothing of the older core that failed after the newer one answered', async () => {
    const cores = answerTwoCores()
    const notes = shallowRef<NoteApi | null>(cores.first)
    const { wrapper, getVault } = mountOn(notes)
    await flushPromises()

    notes.value = cores.second
    await flushPromises()
    cores.failFirst()
    await flushPromises()

    expect(getVault().errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('opens nothing the core answers after the vault was closed', async () => {
    const cores = answerTwoCores()
    const notes = shallowRef<NoteApi | null>(cores.first)
    const { wrapper, getVault } = mountOn(notes)
    await flushPromises()

    wrapper.unmount()
    cores.answerFirst('Old.md')
    await flushPromises()

    expect(getVault().editingPath.value).toBeNull()
  })
})
