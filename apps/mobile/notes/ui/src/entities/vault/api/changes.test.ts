/**
 * The changes of the vault as the phone follows them, read through the real vault client from a VaultService held in
 * memory.
 */
import { describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createVaultWatch } from './changes'

describe('createVaultWatch', () => {
  it('gives each change of the vault with the notes it names and the notes renamed', async () => {
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges() {
          yield { paths: ['Soup.md'] }
          yield { paths: ['Bread.md'], moves: [{ from: 'Loaf.md', to: 'Bread.md' }] }
        },
      },
    })
    const { vault } = createMobileClients(transport)

    const events = []
    for await (const event of createVaultWatch(vault)(new AbortController().signal))
      events.push(event)

    expect(events).toStrictEqual([
      { paths: ['Soup.md'] },
      { paths: ['Bread.md'], renamed: [{ from: 'Loaf.md', to: 'Bread.md' }] },
    ])
  })

  it('gives the opening message of the stream and skips the keepalives after it', async () => {
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges() {
          yield {}
          yield {}
          yield { paths: ['Soup.md'] }
          yield {}
          yield { isReloadRequired: true }
        },
      },
    })
    const { vault } = createMobileClients(transport)

    const events = []
    for await (const event of createVaultWatch(vault)(new AbortController().signal))
      events.push(event)

    expect(events).toStrictEqual([{ paths: [] }, { paths: ['Soup.md'] }, { paths: [] }])
  })

  it('gives a change that only renames notes', async () => {
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges() {
          yield {}
          yield { moves: [{ from: 'Loaf.md', to: 'Bread.md' }] }
        },
      },
    })
    const { vault } = createMobileClients(transport)

    const events = []
    for await (const event of createVaultWatch(vault)(new AbortController().signal)) events.push(event)

    expect(events).toStrictEqual([{ paths: [] }, { paths: [], renamed: [{ from: 'Loaf.md', to: 'Bread.md' }] }])
  })

  it('gives a change that names nothing after the paths and renames of a reload', async () => {
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges() {
          yield {
            paths: ['Bread.md'],
            moves: [{ from: 'Loaf.md', to: 'Bread.md' }],
            isReloadRequired: true,
          }
        },
      },
    })
    const { vault } = createMobileClients(transport)

    const events = []
    for await (const event of createVaultWatch(vault)(new AbortController().signal))
      events.push(event)

    expect(events).toStrictEqual([
      { paths: ['Bread.md'], renamed: [{ from: 'Loaf.md', to: 'Bread.md' }] },
      { paths: [] },
    ])
  })

  it('gives a later follower a change that names nothing over the same stream', async () => {
    let streamCount = 0
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges(_request, context) {
          streamCount += 1
          yield { paths: ['Soup.md'] }
          await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
        },
      },
    })
    const watch = createVaultWatch(createMobileClients(transport).vault)
    const listening = new AbortController()

    const first = await watch(listening.signal).next()
    const later = await watch(listening.signal).next()
    listening.abort()

    expect(first.value).toStrictEqual({ paths: ['Soup.md'] })
    expect(later.value).toStrictEqual({ paths: [] })
    expect(streamCount).toBe(1)
  })

  it('stops once the signal is aborted', async () => {
    const transport = createCoreTransport({
      vault: {
        async *watchVaultChanges(_request, context) {
          yield { paths: ['Soup.md'] }
          await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
        },
      },
    })
    const { vault } = createMobileClients(transport)
    const listening = new AbortController()

    const seen: string[] = []
    const following = (async () => {
      for await (const event of createVaultWatch(vault)(listening.signal)) {
        seen.push(...(event.paths ?? []))
        listening.abort()
      }
    })()

    await following.catch(() => undefined)
    expect(seen).toStrictEqual(['Soup.md'])
  })
})
