import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { SlotCommand } from '@numen/plugin-sdk'
import { BAR, useBarSlotMenu } from './useBarSlotMenu'

const COUNT: SlotCommand = {
  kind: 'command',
  key: 'org.example.words/command/count',
  pluginId: 'org.example.words',
  command: 'org.example.words:count',
  title: 'Count words',
  shortcut: '',
  hasItems: false,
}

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

    slotMenu.open(() => ({ target: BAR, entries: [COUNT, LANGUAGE] }))
    await flushPromises()

    expect(slotMenu.target.value).toBe(BAR)
    expect(slotMenu.menu.value?.items).toHaveLength(1)
    slotMenu.close()
  })
})
