/**
 * Following the changes of the vault while a part of the page is shown.
 */
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { VaultChangeEvent } from '@numen/plugin-loader'
import { useVaultChanges } from './useVaultChanges'
import { createVaultStream } from '@/shared/testing/vaultStream'

function follow(stream: ReturnType<typeof createVaultStream>) {
  const changes: VaultChangeEvent[] = []
  const wrapper = mount(
    defineComponent({
      setup() {
        useVaultChanges(stream.watch, (event) => changes.push(event))
        return () => h('div')
      },
    }),
  )
  return { wrapper, changes }
}

describe('useVaultChanges', () => {
  it('passes each vault change to the handler',async () => {
    const stream = createVaultStream()
    const { wrapper, changes } = follow(stream)
    await flushPromises()

    stream.send({ paths: ['Soup.md'] })
    stream.send({ paths: ['Bread.md'] })
    await flushPromises()

    expect(changes).toStrictEqual([{ paths: ['Soup.md'] }, { paths: ['Bread.md'] }])
    wrapper.unmount()
  })

  it('stops following after the component is unmounted',async () => {
    const stream = createVaultStream()
    const { wrapper } = follow(stream)
    await flushPromises()

    wrapper.unmount()
    await flushPromises()

    expect(stream.opened).toHaveLength(1)
    expect(stream.opened[0]?.signal.aborted).toBe(true)
  })

  it('follows again after the core ends the stream', async () => {
    const stream = createVaultStream()
    const { wrapper, changes } = follow(stream)
    await flushPromises()

    stream.end()
    await vi.waitFor(() => expect(stream.opened).toHaveLength(2), { timeout: 5_000 })
    stream.send({ paths: ['Soup.md'] })
    await flushPromises()

    expect(changes).toStrictEqual([{ paths: ['Soup.md'] }])
    wrapper.unmount()
  })
})
