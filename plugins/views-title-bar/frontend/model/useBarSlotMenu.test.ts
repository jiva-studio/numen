import { describe, expect, it, vi } from 'vitest'
import { TITLE_BAR_WORDS } from '../lib/words'
import { buildCommand } from '../testing/entries'
import { BAR, useBarSlotMenu } from './useBarSlotMenu'

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('useBarSlotMenu', () => {
  it('ignores listItems errors when no reportError handler is provided', async () => {
    const failing = vi.fn(async () => {
      throw new Error('boom')
    })
    const menu = useBarSlotMenu({
      getListItems: () => failing,
      getReportError: () => undefined,
      words: TITLE_BAR_WORDS,
    })

    menu.open(() => ({ target: BAR, entries: [buildCommand('a', { hasItems: true })] }))
    await flush()

    expect(failing).toHaveBeenCalledTimes(1)
  })

  it('forwards listItems errors to the current reportError handler', async () => {
    const failure = new Error('load failed')
    const reportError = vi.fn()
    const menu = useBarSlotMenu({
      getListItems: () => async () => {
        throw failure
      },
      getReportError: () => reportError,
      words: TITLE_BAR_WORDS,
    })

    menu.open(() => ({ target: BAR, entries: [buildCommand('a', { hasItems: true })] }))
    await flush()

    expect(reportError).toHaveBeenCalledWith(failure)
  })
})
