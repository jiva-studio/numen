import { describe, expect, it, vi } from 'vitest'
import { createCoreHandlerTransport } from '@numen/core-client/testing'
import { createWindowApp } from './createWindowApp'

describe('an error the window does not handle', () => {
  it('is written to the application log', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const writeLog = vi.fn(() => ({}))
    const transport = createCoreHandlerTransport({ writeLog })
    createWindowApp({ transport, keepalive: transport }, window)
    const link = document.createElement('a')
    link.addEventListener('click', () => {
      throw new Error('The link has no address')
    })

    link.click()

    await vi.waitFor(() => {
      expect(writeLog).toHaveBeenCalledWith(
        expect.objectContaining({
          source: 'window',
          message: 'The link has no address',
          propertiesJson: {
            name: '"Error"',
            stack: expect.stringContaining('The link has no address'),
          },
        }),
        expect.anything(),
      )
    })
  })
})
