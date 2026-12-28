import { describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/result'
import type { BufferEditor } from '../src/buffers'
import { createMockBufferHost } from '../src/testing/mockBuffers'

const EDITOR: BufferEditor = {
  read: async () => asFailure('notFound'),
  write: async () => asFailure('notFound'),
  isSameText: () => false,
  getText: () => '',
  canReplaceText: () => true,
  replaceText: () => undefined,
}

describe('the mock buffer host', () => {
  it('opens no file, since it cannot save one', () => {
    expect(() => createMockBufferHost().open('a.txt', EDITOR)).toThrowError('a.txt')
  })

  it('runs the handlers when the window quits', async () => {
    const host = createMockBufferHost()
    const handler = vi.fn(async () => undefined)
    host.addFlushHandler(handler)

    await host.flush()

    expect(handler).toHaveBeenCalledOnce()
  })

  it('writes out no handler that was release', async () => {
    const host = createMockBufferHost()
    const handler = vi.fn(async () => undefined)
    host.addFlushHandler(handler).dispose()

    await host.flush()

    expect(handler).not.toHaveBeenCalled()
  })
})
