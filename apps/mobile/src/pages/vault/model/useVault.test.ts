/** The note being written follows the person: what a note they left answers closes nothing of the next one. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { useVault } from './useVault'

vi.mock('@capacitor/core', () => ({
  registerPlugin: () => ({ start: async () => ({ port: 45123, dir: '/data' }) }),
}))

afterEach(() => {
  vi.unstubAllGlobals()
})

const createResponse = (body: object): Response =>
  new Response(JSON.stringify(body), { headers: { 'content-type': 'application/json' } })

describe('the note being written', () => {
  it('stays open when the read of a note the person left fails', async () => {
    const reads: Array<(answer: Response) => void> = []
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => {
      const method = String(input instanceof Request ? input.url : input)
        .split('/')
        .pop()
      if (method !== 'ReadNote') return Promise.resolve(createResponse({}))
      return new Promise<Response>((resolve) => reads.push(resolve))
    })
    let vault!: ReturnType<typeof useVault>
    const wrapper = mount(
      defineComponent({
        setup() {
          vault = useVault()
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
})
