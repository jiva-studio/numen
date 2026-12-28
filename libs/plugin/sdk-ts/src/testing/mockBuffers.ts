import type { BufferHost } from '../buffers'
import type { Disposable } from '../types'

// MockBufferHost is a BufferHost that holds what it is given, so a test can write the window out as a quit does.
export interface MockBufferHost extends BufferHost {
  // Runs every flush handler.
  flush(): Promise<void>
}

// createMockBufferHost builds a buffer host that keeps flush handlers in memory. Its `open` throws:
// the code that saves a file is the window's, and no part of the SDK.
export function createMockBufferHost(): MockBufferHost {
  const handlers = new Set<() => Promise<void>>()
  const release = (release: () => void): Disposable => ({ dispose: release })
  return {
    open: (path) => {
      throw new Error(`the mock buffer host cannot open ${path}`)
    },
    addFlushHandler: (handler) => {
      handlers.add(handler)
      return release(() => handlers.delete(handler))
    },
    flush: async () => {
      await Promise.all([...handlers].map((handler) => handler()))
    },
  }
}
