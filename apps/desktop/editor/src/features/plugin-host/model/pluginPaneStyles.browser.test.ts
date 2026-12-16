import { afterEach, describe, expect, it } from 'vitest'
import { EditorView, highlightActiveLine } from '@codemirror/view'
import { defineComponent, h, onMounted, ref } from 'vue'
import { createPluginPanes } from '@/testing/pluginPanes'

const READING_FONT = 'Georgia, serif'

const readingTheme = EditorView.theme({
  '&': { fontFamily: READING_FONT },
  '.cm-scroller': { fontFamily: 'inherit' },
  '.cm-activeLine': { backgroundColor: 'transparent' },
})

const createTextPane = (text: string, extensions: readonly (typeof readingTheme)[] = []) =>
  defineComponent({
    setup() {
      const parent = ref<HTMLElement | null>(null)
      onMounted(() => {
        const element = parent.value
        if (!element) return
        const root = element.getRootNode()
        new EditorView({
          parent: element,
          root: root instanceof ShadowRoot || root instanceof Document ? root : document,
          doc: text,
          extensions: [highlightActiveLine(), ...extensions],
        })
      })
      return () => h('div', { ref: parent })
    },
  })

const { createPluginContext, openTab, closeTabs } = createPluginPanes()

createPluginContext('tools-saved-search').register.addTabKind({
  kind: 'saved-search',
  title: 'Saved Search',
  open: (path: string) => ({ path }),
  component: createTextPane('words("lantern")'),
})

createPluginContext('views-media-viewer').register.addReader({
  id: 'media-viewer',
  component: createTextPane('The lantern keeper climbs the tower at dusk.', [readingTheme]),
})

createPluginContext('notes').register.addTabKind({
  kind: 'note',
  title: 'Note',
  component: createTextPane('# Lantern keeper', [readingTheme]),
})

const hasScrollerRule = (sheet: CSSStyleSheet): boolean =>
  [...sheet.cssRules].some(
    (rule) => rule instanceof CSSStyleRule && rule.selectorText.includes('.cm-scroller'),
  )

const countEditorSheets = (pane: HTMLElement): number => {
  const root = pane.querySelector('[data-plugin-id]')?.shadowRoot
  if (!root) throw new Error('the pane drew no shadow root')
  if (!root.querySelector('.cm-scroller')) throw new Error('the pane drew no code editor')
  return root.adoptedStyleSheets.filter(hasScrollerRule).length
}

const COPIED_RULES =
  'the pane also holds a copy of the code editor rules the saved search drew into the window, and that copy, adopted after the sheet of its own editor, puts back the monospace face and the line highlight its theme clears'

afterEach(closeTabs)

describe('the code editor of a plugin pane', () => {
  it('keeps one set of editor rules in a transcript opened after a saved search', async () => {
    expect(countEditorSheets(await openTab('reader:media-viewer', 'Lecture.mp3'))).toBe(1)

    await openTab('saved-search', 'Lantern search.md')

    expect(
      countEditorSheets(await openTab('reader:media-viewer', 'Lecture.mp3')),
      COPIED_RULES,
    ).toBe(1)
  })

  it('keeps one set of editor rules in a note editor opened after a saved search', async () => {
    await openTab('saved-search', 'Lantern search.md')

    expect(countEditorSheets(await openTab('note', 'Lantern keeper.md')), COPIED_RULES).toBe(1)
  })
})
