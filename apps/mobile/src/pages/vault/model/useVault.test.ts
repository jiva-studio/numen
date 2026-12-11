/**
 * The active note editor tracks the currently selected path and ignores late failures from closed
 * notes, exercised through the real NoteApi over a stubbed transport.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, shallowRef } from 'vue'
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
