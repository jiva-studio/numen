import { describe, expect, it, vi } from 'vitest'
import { createMessageRecorder } from './messageRecorder'

const record = {
  level: 'error',
  source: 'window',
  message: 'Window message from source',
  properties: { component: 'source' },
} as const

describe('createMessageRecorder', () => {
  it('writes the record to the application log', () => {
    const writeLog = vi.fn(async () => undefined)

    createMessageRecorder({ writeLog })(record)

    expect(writeLog).toHaveBeenCalledWith(record)
  })

  it('drops a write that fails', async () => {
    const writeLog = vi.fn(() => Promise.reject(new Error('the log is down')))

    expect(() => createMessageRecorder({ writeLog })(record)).not.toThrow()
    await Promise.resolve()
  })
})
