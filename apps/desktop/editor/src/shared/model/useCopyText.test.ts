import { afterEach, describe, expect, it, vi } from 'vitest'
import { formatError } from '@/shared/api/errors'
import { createMessageLog } from './notices/messages'
import { useCopyText } from './useCopyText'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('useCopyText', () => {
  it('writes text to the clipboard and clears isCopied after the timeout', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn(() => Promise.resolve())
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const log = createMessageLog()
    const { isCopied, copy } = useCopyText(() => 'copied value', log.getWriter('clipboard'))

    copy()
    await Promise.resolve()

    expect(writeText).toHaveBeenCalledExactlyOnceWith('copied value')
    expect(isCopied.value).toBe(true)
    expect(log.messages.value).toStrictEqual([])

    vi.advanceTimersByTime(1500)
    expect(isCopied.value).toBe(false)
  })

  it('writes the failure to the message writer when the clipboard rejects', async () => {
    const failure = new Error('denied')
    vi.stubGlobal('navigator', {
      clipboard: { writeText: () => Promise.reject(failure) },
    })
    const log = createMessageLog()
    const { isCopied, copy } = useCopyText(() => 'secret', log.getWriter('clipboard'))

    copy()
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(isCopied.value).toBe(false)
    expect(log.messages.value).toMatchObject([{ severity: 'error', text: formatError(failure) }])
  })

  it('does nothing where there is no clipboard', () => {
    vi.stubGlobal('navigator', {})
    const log = createMessageLog()
    const { isCopied, copy } = useCopyText(() => 'secret', log.getWriter('clipboard'))

    copy()

    expect(isCopied.value).toBe(false)
    expect(log.messages.value).toStrictEqual([])
  })
})
