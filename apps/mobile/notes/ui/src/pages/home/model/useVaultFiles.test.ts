/**
 * The files of the vault, read through the real file client from a FileService held in memory, and listed again
 * when the vault changes.
 */
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import { createCoreTransport } from '@numen/core-client/testing'
import { createFileApi } from '@/entities/file'
import { createMobileClients } from '@/shared/api/clients'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { createVaultStream } from '@/shared/testing/vaultStream'
import { useVaultFiles } from './useVaultFiles'

function createVault(names: string[]) {
  let failure: ConnectError | null = null
  const transport = createCoreTransport({
    files: {
      listFiles: () => {
        if (failure) throw failure
        return {
          entries: names.map((name) => ({ path: name, name, isNote: name.endsWith('.md') })),
        }
      },
    },
  })
  return {
    api: createFileApi(createMobileClients(transport), 'test.history'),
    fail: (why: ConnectError | null) => {
      failure = why
    },
  }
}

function showFiles(
  vault: ReturnType<typeof createVault>,
  stream: ReturnType<typeof createVaultStream>,
) {
  let listing!: ReturnType<typeof useVaultFiles>
  const failures: ActionFailure[] = []
  const wrapper = mount(
    defineComponent({
      setup() {
        listing = useVaultFiles(vault.api, stream.watch, (failure) => failures.push(failure))
        return () => h('div')
      },
    }),
  )
  return { wrapper, listing, failures }
}

const getPaths = (listing: ReturnType<typeof useVaultFiles>) =>
  listing.files.value.map((file) => file.path)

describe('useVaultFiles', () => {
  it('lists the files of the vault', async () => {
    const stream = createVaultStream()
    const { wrapper, listing } = showFiles(
      createVault(['Cooking.md', 'Bread.md', 'Guide.pdf']),
      stream,
    )
    expect(listing.isLoading.value).toBe(true)
    await flushPromises()

    expect(listing.isLoading.value).toBe(false)
    expect(getPaths(listing)).toStrictEqual(['Bread.md', 'Cooking.md', 'Guide.pdf'])
    wrapper.unmount()
  })

  it('shows a file that sync brings once the vault reports it', async () => {
    const names = ['Cooking.md']
    const stream = createVaultStream()
    const { wrapper, listing } = showFiles(createVault(names), stream)
    await flushPromises()

    names.push('Soup.md')
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(getPaths(listing)).toStrictEqual(['Cooking.md', 'Soup.md'])
    wrapper.unmount()
  })

  it('shows a file that sync brings after the core ended the stream and the listing followed it again', async () => {
    const names = ['Cooking.md']
    const stream = createVaultStream()
    const { wrapper, listing } = showFiles(createVault(names), stream)
    await flushPromises()

    stream.end()
    await vi.waitFor(() => expect(stream.opened).toHaveLength(2), { timeout: 5_000 })
    names.push('Soup.md')
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(getPaths(listing)).toContain('Soup.md')
    wrapper.unmount()
  })

  it('says why the files could not be listed and keeps those listed before', async () => {
    const vault = createVault(['Cooking.md'])
    const stream = createVaultStream()
    const { wrapper, listing, failures } = showFiles(vault, stream)
    await flushPromises()

    vault.fail(new ConnectError('numen is still starting', Code.Unavailable))
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(failures).toStrictEqual([
      { title: 'Files not listed', reason: 'Numen is busy; try again' },
    ])
    expect(getPaths(listing)).toStrictEqual(['Cooking.md'])
    wrapper.unmount()
  })

  it('marks a file downloaded on the phone', async () => {
    const vault = createVault(['Guide.pdf'])
    const { wrapper, listing } = showFiles(vault, createVaultStream())
    await flushPromises()

    listing.setAbsent('Guide.pdf', false)

    expect(listing.files.value[0]?.isAbsent).toBe(false)
    wrapper.unmount()
  })
})
