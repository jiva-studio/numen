import { afterEach, describe, expect, it, vi } from 'vitest'
import { createCoreHandlerTransport } from '@numen/core-client/testing'
import { formatErrorMessage } from '@numen/result'
import { setLanguage } from '@numen/ui'
import { createWindowApp } from './createWindowApp'

afterEach(() => setLanguage('en'))

describe('an error the window does not handle', () => {
  it('is written to the application log', async () => {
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

describe('the message of an error', () => {
  it('follows the language of the window', () => {
    const transport = createCoreHandlerTransport({ writeLog: () => ({}) })
    createWindowApp({ transport, keepalive: transport }, window)
    expect(formatErrorMessage(undefined)).toBe('Numen is not responding; retrying')

    setLanguage('ru')

    expect(formatErrorMessage(undefined)).toBe('Numen не отвечает; повторяем попытку')
  })
})
