import { EditorView } from '@codemirror/view'
import { NOTE_EDITOR } from '@numen/plugin-sdk'
import { createMockHostServices } from '@numen/plugin-sdk/testing'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { EmbeddedNote } from './widget'

function createEmbed(path: string) {
  const host = createMockHostServices({ resolveNote: () => Promise.resolve(path) })
  const view = new EditorView()
  const reference = { name: 'Lake', section: '', chain: ['Lake.md', 'Survey.md'] }
  const widget = new EmbeddedNote(host, reference, false)
  const element = widget.toDOM(view)
  return { view, widget, element, host, reference }
}

describe('embedded note lifecycle', () => {
  it.each(['', 'Lake.md', 'Survey.md'])(
    'stops before mounting a missing or cyclic target %s',
    async (path) => {
      const { view, widget, element, host } = createEmbed(path)
      await flushPromises()
      expect(host.getMountedViews()).toHaveLength(0)
      expect(element.textContent).toContain('Lake')
      widget.destroy(element)
      view.destroy()
    },
  )

  it('disposes the mounted editor after CodeMirror reuses its DOM', async () => {
    const { view, widget, element, host, reference } = createEmbed('Water.md')
    await flushPromises()
    expect(host.getMountedViews()).toMatchObject([{ capability: NOTE_EDITOR, isDisposed: false }])
    const next = new EmbeddedNote(host, reference, false)
    expect(next.eq(widget)).toBe(true)
    next.destroy(element)
    expect(host.getMountedViews()[0]?.isDisposed).toBe(true)
    view.destroy()
  })

  it('drops late resolution when the embed is removed', async () => {
    const { view, widget, element, host } = createEmbed('Water.md')
    widget.destroy(element)
    await flushPromises()
    expect(host.getMountedViews()).toHaveLength(0)
    view.destroy()
  })
})
