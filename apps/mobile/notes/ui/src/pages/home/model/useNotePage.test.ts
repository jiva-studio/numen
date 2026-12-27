/**
 * The note open on the page, read and written through the real NoteApi over a NoteService held in memory.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createNoteApi } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useNotePage } from './useNotePage'

function createVault(bodies: Record<string, string>, failWrite = false) {
  const reads: Array<(answer: object) => void> = []
  const writes: Array<(answer: object) => void> = []
  const isHeld = { value: false }
  const transport = createCoreTransport({
    notes: {
      readNote: (request) => {
        if (isHeld.value) return new Promise((resolve) => reads.push(resolve))
        const body = bodies[request.path]
        return body === undefined ? { error: NOTE_ERROR_CODE.NOT_FOUND } : { body }
      },
      writeNote: (request) => {
        if (isHeld.value) return new Promise((resolve) => writes.push(resolve))
        if (failWrite) return { error: NOTE_ERROR_CODE.CONFLICT }
        bodies[request.path] = request.body
        return {}
      },
    },
  })
  return {
    notes: createNoteApi(createMobileClients(transport).notes),
    bodies,
    reads,
    writes,
    isHeld,
  }
}

afterEach(() => vi.useRealTimers())

function openPage(vault: ReturnType<typeof createVault>) {
  const failures: ActionFailure[] = []
  let closed = 0
  let page!: ReturnType<typeof useNotePage>
  const wrapper = mount(
    defineComponent({
      setup() {
        page = useNotePage(
          vault.notes,
          browserTimer,
          (failure) => failures.push(failure),
          () => {
            closed += 1
          },
        )
        return () => h('div')
      },
    }),
  )
  return { page, failures, getClosed: () => closed, wrapper }
}

describe('useNotePage', () => {
  it('opens a note with no text for editing, and reads it after Done though it is still empty', async () => {
    const { page, wrapper } = openPage(createVault({ 'Cooking.md': '\n' }))
    page.open('Cooking.md')
    await flushPromises()
    expect(page.isEditing.value).toBe(true)

    page.toggle()
    await flushPromises()

    expect(page.isEditing.value).toBe(false)
    wrapper.unmount()
  })

  it('reads the note it opens', async () => {
    const { page, wrapper } = openPage(createVault({ 'Cooking.md': 'salt' }))
    page.open('Cooking.md')
    await flushPromises()

    expect(page.editor.value?.prose.value).toBe('salt')
    expect(page.isEditing.value).toBe(false)
    wrapper.unmount()
  })

  it('writes what the person edited when done, and reads the note again', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const { page, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()

    page.toggle()
    page.editor.value?.setProse('pepper')
    page.toggle()
    await flushPromises()

    expect(vault.bodies['Cooking.md']).toBe('pepper')
    expect(page.isEditing.value).toBe(false)
    expect(page.editor.value?.prose.value).toBe('pepper')
    wrapper.unmount()
  })

  it('reads the open note again only for a change that names it', async () => {
    const vault = createVault({ 'Cooking.md': 'salt', 'Bread.md': 'flour' })
    const { page, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()

    vault.bodies['Cooking.md'] = 'salt and pepper'
    page.applyChange(['Bread.md'])
    await flushPromises()
    expect(page.editor.value?.prose.value).toBe('salt')

    page.applyChange(['Bread.md', 'Cooking.md'])
    await flushPromises()
    expect(page.editor.value?.prose.value).toBe('salt and pepper')
    wrapper.unmount()
  })

  it('reads the open note again for a change that names nothing, as a stream opened again sends', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const { page, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()

    vault.bodies['Cooking.md'] = 'salt and pepper'
    page.applyChange([])
    await flushPromises()

    expect(page.editor.value?.prose.value).toBe('salt and pepper')
    wrapper.unmount()
  })

  it('stays in editing and says why when the note is not written', async () => {
    const { page, failures, getClosed, wrapper } = openPage(
      createVault({ 'Cooking.md': 'salt' }, true),
    )
    page.open('Cooking.md')
    await flushPromises()

    page.toggle()
    page.editor.value?.setProse('pepper')
    page.toggle()
    await flushPromises()

    expect(page.isEditing.value).toBe(true)
    expect(page.editor.value?.prose.value).toBe('pepper')
    expect(failures).toStrictEqual([
      { title: 'Note not saved', reason: 'It was changed outside Numen' },
    ])
    expect(getClosed()).toBe(0)
    wrapper.unmount()
  })

  it('saves the edits and leaves the page open in editing', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const { page, getClosed, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()
    page.toggle()
    page.editor.value?.setProse('pepper')

    expect(await page.saveEdits()).toBe(true)
    await flushPromises()

    expect(vault.bodies['Cooking.md']).toBe('pepper')
    expect(page.isEditing.value).toBe(true)
    expect(getClosed()).toBe(0)
    wrapper.unmount()
  })

  it('writes the edits once when they are saved while Done is writing them', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const { page, failures, getClosed, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()
    page.toggle()
    page.editor.value?.setProse('pepper')
    vault.isHeld.value = true
    page.toggle()
    const saved = page.saveEdits()
    await flushPromises()
    vault.isHeld.value = false
    vault.bodies['Cooking.md'] = 'pepper'
    vault.writes[0]?.({})

    expect(await saved).toBe(true)
    await flushPromises()
    expect(vault.writes).toHaveLength(1)
    expect(page.isEditing.value).toBe(false)
    expect(page.editor.value?.prose.value).toBe('pepper')
    expect(failures).toStrictEqual([])
    expect(getClosed()).toBe(0)
    wrapper.unmount()
  })

  it('reports a write that does not reach the core and keeps the edits', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const notes = { ...vault.notes, writeNote: () => Promise.reject(new Error('no core')) }
    const { page, failures, wrapper } = openPage({ ...vault, notes })
    page.open('Cooking.md')
    await flushPromises()
    page.toggle()
    page.editor.value?.setProse('pepper')

    expect(await page.saveEdits()).toBe(false)

    expect(failures).toStrictEqual([{ title: 'Note not saved', reason: 'Numen is not responding' }])
    expect(page.editor.value?.prose.value).toBe('pepper')
    wrapper.unmount()
  })

  it('stays in editing and says why when Done does not reach the core', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const notes = { ...vault.notes, writeNote: () => Promise.reject(new Error('no core')) }
    const { page, failures, wrapper } = openPage({ ...vault, notes })
    page.open('Cooking.md')
    await flushPromises()
    page.toggle()
    page.editor.value?.setProse('pepper')

    page.toggle()
    await flushPromises()

    expect(failures).toStrictEqual([{ title: 'Note not saved', reason: 'Numen is not responding' }])
    expect(page.isEditing.value).toBe(true)
    wrapper.unmount()
  })

  it('says why and closes the page when the note is not read', async () => {
    const { page, failures, getClosed, wrapper } = openPage(createVault({}))
    page.open('Gone.md')
    await flushPromises()

    expect(failures).toStrictEqual([{ title: 'Note not opened', reason: 'It is not in the vault' }])
    expect(getClosed()).toBe(1)
    wrapper.unmount()
  })

  it('ignores a late failure of a note opened before', async () => {
    const vault = createVault({ 'B.md': 'flour' })
    const { page, failures, getClosed, wrapper } = openPage(vault)
    vault.isHeld.value = true
    page.open('A.md')
    await flushPromises()
    vault.isHeld.value = false
    page.open('B.md')
    await flushPromises()
    vault.reads[0]?.({ error: NOTE_ERROR_CODE.NOT_FOUND })
    await flushPromises()

    expect(page.editor.value?.prose.value).toBe('flour')
    expect(failures).toStrictEqual([])
    expect(getClosed()).toBe(0)
    wrapper.unmount()
  })

  it('leaves the page alone when a write of a note it left answers', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const { page, failures, getClosed, wrapper } = openPage(vault)
    page.open('Cooking.md')
    await flushPromises()

    page.toggle()
    page.editor.value?.setProse('pepper')
    vault.isHeld.value = true
    page.toggle()
    await flushPromises()
    page.stop()
    vault.writes[0]?.({})
    await flushPromises()

    expect(vault.writes).toHaveLength(1)
    expect(getClosed()).toBe(0)
    expect(failures).toStrictEqual([])
    wrapper.unmount()
  })
})

describe('the timer of the save after a pause', () => {
  async function editWithTime() {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'performance'] })
    const vault = createVault({ 'Cooking.md': 'salt', 'Bread.md': 'flour' })
    const opened = openPage(vault)
    opened.page.open('Cooking.md')
    await flushPromises()
    opened.page.toggle()
    opened.page.editor.value?.setProse('pepper')
    return { vault, ...opened }
  }

  it.each<{ way: string; end: (opened: Awaited<ReturnType<typeof editWithTime>>) => unknown }>([
    { way: 'the screen is unmounted', end: ({ wrapper }) => wrapper.unmount() },
    { way: 'the page is left', end: ({ page }) => page.stop() },
    { way: 'another note opens', end: ({ page }) => page.open('Bread.md') },
    { way: 'the edits are saved', end: ({ page }) => page.saveEdits() },
  ])('ends when $way', async ({ end }) => {
    const opened = await editWithTime()
    expect(vi.getTimerCount()).toBe(1)

    await end(opened)

    expect(vi.getTimerCount()).toBe(0)
    opened.wrapper.unmount()
  })

  it('does not start again when a change read before the screen was unmounted arrives after it', async () => {
    const { vault, page, wrapper } = await editWithTime()
    vault.isHeld.value = true
    page.applyChange([])
    await flushPromises()

    wrapper.unmount()
    vault.reads[0]?.({ body: 'salt' })
    await flushPromises()

    expect(vi.getTimerCount()).toBe(0)
    expect(vault.bodies['Cooking.md']).toBe('salt')
  })
})
