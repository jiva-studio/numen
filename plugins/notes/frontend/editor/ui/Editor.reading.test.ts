/**
 * The editor of a note that is read and not typed into: no Markdown marks, and links that open on a tap.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EditorSelection } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { forceParsing } from '@codemirror/language'
import Editor from './Editor.vue'

const mounted: { unmount: () => void }[] = []

const mountEditor = (modelValue: string, isReadonly = true) => {
  const wrapper = mount(Editor, { attachTo: document.body, props: { modelValue, isReadonly } })
  mounted.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  return { wrapper, view }
}

const readPage = (view: EditorView): string => {
  forceParsing(view, view.state.doc.length, 5000)
  return [...view.contentDOM.querySelectorAll('.cm-line')]
    .map((line) => line.textContent)
    .join('\n')
}

const select = (view: EditorView, anchor: number, head = anchor) =>
  view.dispatch({ selection: EditorSelection.single(anchor, head) })

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.restoreAllMocks()
  document.getSelection()?.removeAllRanges()
  document.body.innerHTML = ''
})

const MARKS = [
  { name: 'the hashes of a heading', doc: 'up\n\n### Entropy', at: 'Entropy', mark: '###' },
  { name: 'the asterisks of bold text', doc: 'a **warm** day', at: 'warm', mark: '**' },
  { name: 'the asterisks of italic text', doc: 'a *warm* day', at: 'warm', mark: '*' },
  { name: 'the backticks of inline code', doc: 'run `make` now', at: 'make', mark: '`' },
  { name: 'the brackets of a wikilink', doc: 'see [[Atlas]] now', at: 'Atlas', mark: '[[' },
  { name: 'the address of a link', doc: 'go [there](note.md) now', at: 'there', mark: 'note.md' },
  { name: 'the mark of a quotation', doc: 'up\n\n> calm', at: 'calm', mark: '>' },
  { name: 'the dashes of a rule', doc: 'up\n\n---\n\ndown', at: '--\n', mark: '---' },
  { name: 'the source of a picture', doc: 'see ![tide](tide.png)', at: 'tide]', mark: 'tide.png' },
]

describe('a note that is read', () => {
  it('keeps a table at the start of the note when the reader starts editing', async () => {
    const body = '| a | b |\n| - | - |\n| 1 | 2 |'
    const { wrapper, view } = mountEditor(body)
    select(view, body.indexOf('1'))
    await wrapper.setProps({ isReadonly: false })
    const cell = view.contentDOM.querySelector<HTMLElement>('.cm-cell[data-from]')
    expect(cell?.getAttribute('contenteditable')).toBe('plaintext-only')
    cell?.focus()
    cell?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(view.contentDOM.querySelector('.cm-table')).not.toBeNull()
    expect(view.state.doc.toString()).toBe(body)
  })
  it('shows its first heading without the hashes from the start, and with them once it is editable', async () => {
    const { wrapper, view } = mountEditor('# Entropy\n\nheat')
    expect(readPage(view)).toBe('Entropy\n\nheat')

    await wrapper.setProps({ isReadonly: false })

    expect(readPage(view)).toBe('# Entropy\n\nheat')
  })

  it.each(MARKS)(
    'hides $name with the selection in it, and shows it there once the note is editable',
    async ({ doc, at, mark }) => {
      const { wrapper, view } = mountEditor(doc)
      select(view, doc.indexOf(at) + 1)
      expect(readPage(view)).not.toContain(mark)

      await wrapper.setProps({ isReadonly: false })

      expect(readPage(view)).toContain(mark)
    },
  )

  it.each([
    { name: 'a bare address', doc: 'up\n\nsee https://example.invalid/tide now' },
    { name: 'an address in angle brackets', doc: 'up\n\nsee <https://example.invalid/tide> now' },
  ])('shows $name, which has no other text to stand for it', ({ doc }) => {
    const { view } = mountEditor(doc)

    expect(readPage(view)).toContain('https://example.invalid/tide')
  })

  it.each(MARKS)('hides $name while the whole text is selected', ({ doc, mark }) => {
    const { view } = mountEditor(doc)

    select(view, 0, doc.length)

    expect(readPage(view)).not.toContain(mark)
  })

  it('hides the marks again when it is no longer editable', async () => {
    const { wrapper, view } = mountEditor('a **warm** day', false)
    select(view, 5)
    expect(readPage(view)).toBe('a **warm** day')

    await wrapper.setProps({ isReadonly: true })

    expect(readPage(view)).toBe('a warm day')
  })

  it('gives the keyboard up when it is no longer editable', async () => {
    const { wrapper, view } = mountEditor('heat', false)
    view.focus()
    expect(document.activeElement).toBe(view.contentDOM)

    await wrapper.setProps({ isReadonly: true })

    expect(document.activeElement).not.toBe(view.contentDOM)
  })
})

const LINKS = [
  {
    name: 'a link',
    doc: 'go [there](note.md) now',
    drawn: '.cm-link',
    at: 'there',
    opens: 'note.md',
  },
  {
    name: 'a wikilink',
    doc: 'see [[Atlas]] now',
    drawn: '.cm-wikilink',
    at: 'Atlas',
    opens: 'name://Atlas',
  },
]

const START = { clientX: 40, clientY: 20 }

const press = (
  view: EditorView,
  link: (typeof LINKS)[number],
  init: MouseEventInit = {},
  { end = START, onHeld = () => undefined }: { end?: typeof START; onHeld?: () => void } = {},
) => {
  vi.spyOn(view, 'posAtCoords').mockReturnValue(link.doc.indexOf(link.at) + 1)
  const target = view.contentDOM.querySelector(link.drawn)
  if (!target) throw new Error(`the editor drew no ${link.drawn}`)
  const send = (type: string, at: MouseEventInit) =>
    target.dispatchEvent(
      new MouseEvent(type, { bubbles: true, cancelable: true, detail: 1, ...at, ...init }),
    )
  send('mousedown', START)
  if (end !== START) send('mousemove', { ...end, buttons: 1 })
  onHeld()
  send('mouseup', end)
  send('click', end)
}

describe.each(LINKS)('$name', (link) => {
  it('opens on a tap in a note that is read', () => {
    const { wrapper, view } = mountEditor(link.doc)

    press(view, link)

    expect(wrapper.emitted('open')).toEqual([[link.opens]])
  })

  it('does not open on a tap in a note that is edited', () => {
    const { wrapper, view } = mountEditor(link.doc, false)

    press(view, link)

    expect(wrapper.emitted('open')).toBeUndefined()
  })

  it.each([
    ['read', true],
    ['edited', false],
  ])('opens once on a click with Ctrl in a note that is %s', (_name, isReadonly) => {
    const { wrapper, view } = mountEditor(link.doc, isReadonly)

    press(view, link, { ctrlKey: true })

    expect(wrapper.emitted('open')).toEqual([[link.opens]])
  })

  it('opens on a tap again once the note is no longer edited', async () => {
    const { wrapper, view } = mountEditor(link.doc, false)
    await wrapper.setProps({ isReadonly: true })

    press(view, link)

    expect(wrapper.emitted('open')).toEqual([[link.opens]])
  })

  it('does not open when the finger moved over it', () => {
    const { wrapper, view } = mountEditor(link.doc)

    press(view, link, {}, { end: { clientX: 120, clientY: 20 } })

    expect(wrapper.emitted('open')).toBeUndefined()
  })

  it('does not open when a long press selected its words', () => {
    const { wrapper, view } = mountEditor(link.doc)
    const from = link.doc.indexOf(link.at)

    press(
      view,
      link,
      {},
      {
        onHeld: () => {
          select(view, from, from + link.at.length)
          const words = view.contentDOM.querySelector(link.drawn)
          if (words) document.getSelection()?.selectAllChildren(words)
        },
      },
    )

    expect(wrapper.emitted('open')).toBeUndefined()
  })
})

describe('a tap on plain text of a note that is read', () => {
  it('opens nothing', () => {
    const { wrapper, view } = mountEditor('go [there](note.md) now')
    vi.spyOn(view, 'posAtCoords').mockReturnValue(1)

    for (const type of ['mousedown', 'mouseup', 'click'])
      view.contentDOM
        .querySelector('.cm-line')
        ?.dispatchEvent(
          new MouseEvent(type, { bubbles: true, cancelable: true, detail: 1, ...START }),
        )

    expect(wrapper.emitted('open')).toBeUndefined()
  })
})
