import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createNamedIcon } from '@numen/ui'
import type { Component } from 'vue'
import { NOTE_EDITOR, type HostServices } from '@numen/plugin-sdk'
import { activate, deactivate } from './index'
import { createEditorSettingsContext } from './testing/editorSettings'

/** Host services whose vault offers no notes. */
const NO_NOTES = { vault: {}, ui: {} } as unknown as HostServices

const ICON_LOAD_TIMEOUT = 30_000

const drawIcon = (icon: Component): Promise<string> => {
  const wrapper = mount(icon)
  return vi.waitFor(
    () => {
      const svg = wrapper.find('svg')
      expect(svg.exists()).toBe(true)
      return svg.element.innerHTML
    },
    { timeout: ICON_LOAD_TIMEOUT, interval: 50 },
  )
}

describe('the icon of the notes in the tab strip', () => {
  it(
    'is drawn for the note tab kind as the file-text icon the manifest names',
    async () => {
      const { context } = createEditorSettingsContext()
      activate(context, NO_NOTES)
      const tabKind = vi.mocked(context.register.addTabKind).mock.calls[0]?.[0].icon
      if (!tabKind) throw new Error('the plugin registered a tab kind without an icon')

      expect(await drawIcon(tabKind)).toBe(await drawIcon(createNamedIcon('file-text')))
    },
    ICON_LOAD_TIMEOUT * 1.5,
  )
})

describe('notes plugin lifecycle', () => {
  it('registers the note tab kind and no reader on activation, since it opens only notes', () => {
    const { context } = createEditorSettingsContext({ lineNumbers: false, softWrap: true })

    activate(context, NO_NOTES)

    expect(context.register.addReader).not.toHaveBeenCalled()
    expect(context.register.addTabKind).toHaveBeenCalledOnce()
    expect(context.register.addTabKind).toHaveBeenCalledWith(
      expect.objectContaining({
        kind: 'note',
        title: 'Note',
      }),
    )
  })

  it('registers the note tab kind before the editor settings have arrived', () => {
    const { context } = createEditorSettingsContext(undefined)

    activate(context, NO_NOTES)

    expect(context.register.addReader).not.toHaveBeenCalled()
    expect(context.register.addTabKind).toHaveBeenCalledOnce()
  })

  it('registers no command, since creating a note is a command of the editor', () => {
    const { context } = createEditorSettingsContext({ lineNumbers: false, softWrap: true })

    activate(context, NO_NOTES)

    expect(context.register.addCommand).not.toHaveBeenCalled()
  })

  it('registers the note-editor view where the host offers the notes of the vault', () => {
    const { context } = createEditorSettingsContext({ lineNumbers: false, softWrap: true })
    const host = {
      vault: { notes: { read: vi.fn(), writeBody: vi.fn() } },
      ui: {},
    } as unknown as HostServices

    activate(context, host)

    expect(context.register.addView).toHaveBeenCalledWith(
      expect.objectContaining({ capability: NOTE_EDITOR }),
    )
  })

  it('runs deactivation hook cleanly', () => {
    expect(() => deactivate()).not.toThrow()
  })
})
