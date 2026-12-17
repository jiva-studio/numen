/**
 * The list of the notes of the vault, read through the real file client from a FileService held in memory, and
 * listed again when the vault changes.
 */
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import { createCoreTransport } from '@numen/core-client/testing'
import { listNotes, type NoteRow } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import { createVaultStream } from '@/shared/testing/vaultStream'
import { useNoteList } from './useNoteList'

function createVault(names: string[]) {
  let failure: ConnectError | null = null
  const transport = createCoreTransport({
    files: {
      listFiles: () => {
        if (failure) throw failure
        return { entries: names.map((name) => ({ path: name, name, isNote: true })) }
      },
    },
  })
  const { files } = createMobileClients(transport)
  return {
    list: () => listNotes(files),
    fail: (why: ConnectError) => {
      failure = why
    },
  }
}

function holdAnswers(list: () => Promise<readonly NoteRow[]>) {
  const held: Array<() => void> = []
  return {
    list: async () => {
      const rows = await list()
      await new Promise<void>((resolve) => held.push(resolve))
      return rows
    },
    release: async (index: number) => {
      held[index]?.()
      await flushPromises()
    },
    getHeldCount: () => held.length,
  }
}

function showList(vault: { list: () => Promise<readonly NoteRow[]> }, stream: ReturnType<typeof createVaultStream>) {
  let list!: ReturnType<typeof useNoteList>
  const wrapper = mount(
    defineComponent({
      setup() {
        list = useNoteList(vault.list, stream.watch)
        return () => h('div')
      },
    }),
  )
  return { wrapper, list }
}

const getPaths = (list: ReturnType<typeof useNoteList>) => list.rows.value.map((row) => row.path)

describe('useNoteList', () => {
  it('lists the notes of the vault', async () => {
    const stream = createVaultStream()
    const { wrapper, list } = showList(createVault(['Cooking.md', 'Bread.md']), stream)
    expect(list.isLoading.value).toBe(true)
    await flushPromises()

    expect(list.isLoading.value).toBe(false)
    expect(getPaths(list)).toStrictEqual(['Bread.md', 'Cooking.md'])
    wrapper.unmount()
  })

  it('shows a note that sync brings once the vault reports it', async () => {
    const names = ['Cooking.md']
    const stream = createVaultStream()
    const { wrapper, list } = showList(createVault(names), stream)
    await flushPromises()

    names.push('Soup.md')
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(getPaths(list)).toStrictEqual(['Cooking.md', 'Soup.md'])
    wrapper.unmount()
  })

  it('shows a note that sync brings after the core ended the stream and the list followed it again', async () => {
    const names = ['Cooking.md']
    const stream = createVaultStream()
    const { wrapper, list } = showList(createVault(names), stream)
    await flushPromises()

    stream.end()
    await vi.waitFor(() => expect(stream.opened).toHaveLength(2), { timeout: 5_000 })
    names.push('Soup.md')
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(getPaths(list)).toContain('Soup.md')
    wrapper.unmount()
  })

  it('says why the notes could not be listed', async () => {
    const vault = createVault(['Cooking.md'])
    vault.fail(new ConnectError('numen is still starting', Code.Unavailable))
    const { wrapper, list } = showList(vault, createVaultStream())
    await flushPromises()

    expect(list.errorMessage.value).toBe('numen is still starting')
    expect(list.rows.value).toStrictEqual([])
    wrapper.unmount()
  })

  it('says no problem before the notes are listed', () => {
    const { wrapper, list } = showList(createVault(['Cooking.md']), createVaultStream())

    expect(list.errorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('keeps the newer list when an older listing answers last', async () => {
    const names = ['Cooking.md']
    const stream = createVaultStream()
    const slow = holdAnswers(createVault(names).list)
    const { wrapper, list } = showList(slow, stream)
    await flushPromises()
    names.push('Soup.md')
    stream.send({ paths: ['Soup.md'] })
    await vi.waitFor(() => expect(slow.getHeldCount()).toBe(2))

    await slow.release(1)
    expect(list.isLoading.value).toBe(false)
    await slow.release(0)

    expect(getPaths(list)).toStrictEqual(['Cooking.md', 'Soup.md'])
    wrapper.unmount()
  })

  it('is loading until the newest listing answers', async () => {
    const stream = createVaultStream()
    const slow = holdAnswers(createVault(['Cooking.md']).list)
    const { wrapper, list } = showList(slow, stream)
    await flushPromises()
    stream.send({ paths: ['Soup.md'] })
    await vi.waitFor(() => expect(slow.getHeldCount()).toBe(2))

    await slow.release(0)
    expect(list.isLoading.value).toBe(true)
    await slow.release(1)

    expect(list.isLoading.value).toBe(false)
    wrapper.unmount()
  })

  it('says nothing of an older listing that failed after a newer one answered', async () => {
    const vault = createVault(['Cooking.md'])
    const stream = createVaultStream()
    let failFirst: (why: Error) => void = () => undefined
    let calls = 0
    const { wrapper, list } = showList(
      {
        list: () => {
          calls += 1
          if (calls > 1) return vault.list()
          return new Promise<readonly NoteRow[]>((_resolve, reject) => {
            failFirst = reject
          })
        },
      },
      stream,
    )
    await flushPromises()
    stream.send({ paths: ['Cooking.md'] })
    await flushPromises()

    failFirst(new ConnectError('numen is still starting', Code.Unavailable))
    await flushPromises()

    expect(list.errorMessage.value).toBe('')
    expect(getPaths(list)).toStrictEqual(['Cooking.md'])
    wrapper.unmount()
  })

  it('shows nothing a listing answers after the list was closed', async () => {
    const slow = holdAnswers(createVault(['Cooking.md']).list)
    const { wrapper, list } = showList(slow, createVaultStream())
    await vi.waitFor(() => expect(slow.getHeldCount()).toBe(1))

    wrapper.unmount()
    await slow.release(0)

    expect(list.rows.value).toStrictEqual([])
    expect(list.isLoading.value).toBe(true)
  })
})
