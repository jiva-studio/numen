/**
 * Text that another device writes into the note while the person types in it: the place of the caret, and the word
 * the keyboard is composing.
 */
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EditorSelection } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import Editor from './Editor.vue'

const mounted: { unmount: () => void }[] = []

/** The editor under a parent that keeps the text the editor gives it, as the store of a note does. */
const mountEditor = (initial: string) => {
  const store = { text: initial, given: [] as string[] }
  const wrapper = mount(Editor, {
    attachTo: document.body,
    props: {
      modelValue: initial,
      'onUpdate:modelValue': async (text: string) => {
        store.text = text
        store.given.push(text)
        await wrapper.setProps({ modelValue: text })
      },
    },
  })
  mounted.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  const changeElsewhere = async (text: string) => {
    store.text = text
    await wrapper.setProps({ modelValue: text })
  }
  return { view, store, changeElsewhere }
}

const readText = (view: EditorView): string => view.state.doc.toString()

const readBeforeCaret = (view: EditorView): string =>
  view.state.sliceDoc(0, view.state.selection.main.head)

const putCaret = (view: EditorView, pos: number) =>
  view.dispatch({ selection: EditorSelection.single(pos) })

const send = (view: EditorView, type: 'compositionstart' | 'compositionend') =>
  view.contentDOM.dispatchEvent(new CompositionEvent(type, { bubbles: true }))

/** Writes the line on the page as the keyboard does, and lets the editor read it from there. */
const composeLine = async (view: EditorView, index: number, text: string) => {
  const node = view.contentDOM.querySelectorAll('.cm-line').item(index).firstChild
  if (!(node instanceof Text)) throw new Error(`line ${index} has no text`)
  node.data = text
  document.getSelection()?.collapse(node, text.length)
  await flushPromises()
}

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('the caret, when the note changes on another device', () => {
  it('stays at its text when a line is added above it', async () => {
    const { view, changeElsewhere } = mountEditor('milk\nbread\ntea\n')
    putCaret(view, 8)

    await changeElsewhere('list\nmilk\nbread\ntea\n')

    expect(readBeforeCaret(view)).toBe('list\nmilk\nbre')
  })

  it('stays at the start of its line when a line is added right above it', async () => {
    const { view, changeElsewhere } = mountEditor('milk\nbread\n')
    putCaret(view, 5)

    await changeElsewhere('milk\ntea\nbread\n')

    expect(readBeforeCaret(view)).toBe('milk\ntea\n')
  })

  it('stays at its text when lines are added above and below it', async () => {
    const { view, changeElsewhere } = mountEditor('milk\nbread\ntea\n')
    putCaret(view, 8)

    await changeElsewhere('list\nmilk\nbread\ntea\nsalt\n')

    expect(readBeforeCaret(view)).toBe('list\nmilk\nbre')
  })

  it('leaves the selected text selected when lines change above and below it', async () => {
    const { view, changeElsewhere } = mountEditor('milk\nbread\ntea\n')
    view.dispatch({ selection: EditorSelection.single(5, 10) })

    await changeElsewhere('oat milk\nbread\ntea, salt\n')

    const { from, to } = view.state.selection.main
    expect(view.state.sliceDoc(from, to)).toBe('bread')
  })

  it('stays at the end of its line when a line is added below it', async () => {
    const { view, changeElsewhere } = mountEditor('milk, eggs\nbread\n')
    putCaret(view, 10)

    await changeElsewhere('milk, eggs\noat milk\nbread\n')

    expect(readBeforeCaret(view)).toBe('milk, eggs')
  })

  it('stays at the end of the text when the text gets a line break at its end', async () => {
    const { view, changeElsewhere } = mountEditor('milk, eggs')
    putCaret(view, 10)

    await changeElsewhere('milk, eggs\n')

    expect(readBeforeCaret(view)).toBe('milk, eggs')
  })
})

describe('a word the keyboard is composing', () => {
  it('is given to the store of the note while it is composed', async () => {
    const { view, store } = mountEditor('milk\nbread\n')
    view.focus()
    send(view, 'compositionstart')

    await composeLine(view, 0, 'milk, eg')

    expect(store.text).toBe('milk, eg\nbread\n')
  })

  it.each([
    {
      where: 'below',
      changed: 'milk, eg\nbread\ntea\n',
      together: 'milk, eggs\nbread\ntea\n',
      before: 'milk, eggs',
    },
    {
      where: 'above',
      changed: 'list\nmilk, eg\nbread\n',
      together: 'list\nmilk, eggs\nbread\n',
      before: 'list\nmilk, eggs',
    },
  ])(
    'keeps every character when a line is added $where it on another device, and the line shows after the word',
    async ({ changed, together, before }) => {
      const { view, store, changeElsewhere } = mountEditor('milk\nbread\n')
      view.focus()
      send(view, 'compositionstart')
      await composeLine(view, 0, 'milk, eg')

      await changeElsewhere(changed)
      expect(readText(view)).toBe('milk, eg\nbread\n')
      await composeLine(view, 0, 'milk, eggs')
      expect(readText(view)).toBe('milk, eggs\nbread\n')

      send(view, 'compositionend')
      await vi.waitFor(() => expect(readText(view)).toBe(together))
      await flushPromises()
      expect(store.text).toBe(together)
      expect(readBeforeCaret(view)).toBe(before)
    },
  )

  it('never gives the store a text without the line another device added', async () => {
    const { view, store, changeElsewhere } = mountEditor('milk\nbread\n')
    view.focus()
    send(view, 'compositionstart')
    await composeLine(view, 0, 'milk, eg')
    await changeElsewhere('milk, eg\nbread\ntea\n')
    store.given.length = 0

    await composeLine(view, 0, 'milk, eggs')
    send(view, 'compositionend')

    await vi.waitFor(() => expect(store.text).toBe('milk, eggs\nbread\ntea\n'))
    expect(store.given.filter((text) => !text.includes('tea'))).toEqual([])
  })
})
