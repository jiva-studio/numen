import { afterEach, describe, expect, it } from 'vitest'
import { createApp, defineComponent, h, nextTick, onMounted, ref, type App } from 'vue'
import {
  createPluginHost,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type AnyTabKind,
} from '@numen/plugin-loader'
import { EDITOR_MODULES } from '@numen/plugin-loader/editor-modules'

const { EditorView, highlightActiveLine } = await EDITOR_MODULES['@codemirror/view']()

const READING_FONT = 'Georgia, serif'

const readingTheme = EditorView.theme({
  '&': { fontFamily: READING_FONT },
  '.cm-scroller': { fontFamily: 'inherit' },
  '.cm-activeLine': { backgroundColor: 'transparent' },
})

/** A pane that draws its text in a code editor, as the transcript and the note editor do. */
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

const kinds = new Map<string, AnyTabKind>()
const apps: App[] = []

const host = createPluginHost({
  window: { ...NO_WINDOW, target: 'desktop.editor' },
  plugins: NO_PLUGINS,
  commands: NO_COMMANDS,
  slots: NO_SLOTS,
  kinds: {
    ...NO_KINDS,
    registerKind: (kind: AnyTabKind) => {
      kinds.set(kind.kind, kind)
      return () => kinds.delete(kind.kind)
    },
  },
  tabs: NO_TABS,
  vault: NO_VAULT,
  work: NO_WORK,
})

host.createContext('md.numen.tools.saved.search').plugin.register.tabKind({
  kind: 'saved-search',
  title: 'Saved Search',
  open: (path: string) => ({ path }),
  component: createTextPane('words("lantern")'),
})

host.createContext('md.numen.views.media.viewer').plugin.register.reader({
  id: 'media-viewer',
  component: createTextPane('The lantern keeper climbs the tower at dusk.', [readingTheme]),
})

const openTab = async (kindId: string, path: string): Promise<HTMLElement> => {
  const kind = kinds.get(kindId)
  if (!kind) throw new Error(`no tab kind ${kindId} was registered`)
  const state = kind.open(path, `tab-${apps.length}`, undefined)
  const element = document.createElement('div')
  element.style.height = '200px'
  document.body.append(element)
  const app = createApp({ render: () => h(kind.pane, { state }) })
  apps.push(app)
  app.mount(element)
  for (let tick = 0; tick < 3; tick += 1) await nextTick()
  return element
}

const findEditorPart = (pane: HTMLElement, selector: string): HTMLElement => {
  const root = pane.querySelector('[data-plugin-id]')?.shadowRoot ?? pane
  const part = root.querySelector<HTMLElement>(selector)
  if (!part) throw new Error(`the pane drew no ${selector}`)
  return part
}

afterEach(() => {
  for (const app of apps.splice(0)) app.unmount()
  document.body.replaceChildren()
})

describe('the code editor of a plugin pane', () => {
  it('keeps the theme of the transcript of an audio file opened after a saved search', async () => {
    const before = await openTab('reader:media-viewer', 'Lecture.mp3')
    expect(getComputedStyle(findEditorPart(before, '.cm-scroller')).fontFamily).toBe(READING_FONT)

    await openTab('saved-search', 'Lantern search.md')
    const after = await openTab('reader:media-viewer', 'Lecture.mp3')

    expect(
      getComputedStyle(findEditorPart(after, '.cm-scroller')).fontFamily,
      'the transcript is drawn in the monospace face of the CodeMirror base theme',
    ).toBe(READING_FONT)
    expect(
      getComputedStyle(findEditorPart(after, '.cm-activeLine')).backgroundColor,
      'the transcript highlights the line of the cursor although its theme clears it',
    ).toBe('rgba(0, 0, 0, 0)')
  })
})
