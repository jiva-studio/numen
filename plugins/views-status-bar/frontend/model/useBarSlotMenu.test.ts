import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { SlotCommand } from '@numen/plugin-sdk'
import { BAR, useBarSlotMenu } from './useBarSlotMenu'

const LANGUAGE: SlotCommand = {
  kind: 'command',
  key: 'org.example.words/command/lang',
  pluginId: 'org.example.words',
  command: 'org.example.words:lang',
  title: 'Language',
  shortcut: '',
  hasItems: true,
}

describe('useBarSlotMenu', () => {
  it('ignores a failed item list read when no error reporter is supplied', async () => {
    const slotMenu = useBarSlotMenu({
      getListItems: () => () => Promise.reject(new Error('list unavailable')),
      getReportError: () => undefined,
      words: { loadingText: 'Loading…' },
    })

    slotMenu.open(() => ({ target: BAR, entries: [LANGUAGE] }))
    await flushPromises()

    expect(slotMenu.target.value).toBe(BAR)
    expect(slotMenu.menu.value).not.toBeNull()
    slotMenu.close()
  })
})
