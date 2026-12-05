import { afterEach, describe, expect, it } from 'vitest'
import { EditorView, highlightActiveLine } from '@codemirror/view'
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
import type { Manifest } from '@numen/core-client'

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

const MANIFESTS = import.meta.glob<Manifest>('../../../../../../../plugins/*/manifest.json', {
  eager: true,
  import: 'default',
})

const createPluginContext = (folder: string) => {
  const manifest = MANIFESTS[`../../../../../../../plugins/${folder}/manifest.json`]
  if (!manifest) throw new Error(`no plugin folder ${folder}`)
  return host.lifecycle.createContext(manifest.id, manifest).plugin
}

createPluginContext('tools-saved-search').register.tabKind({
  kind: 'saved-search',
  title: 'Saved Search',
  open: (path: string) => ({ path }),
  component: createTextPane('words("lantern")'),
})

createPluginContext('views-media-viewer').register.reader({
  id: 'media-viewer',
  component: createTextPane('The lantern keeper climbs the tower at dusk.', [readingTheme]),
})

createPluginContext('notes').register.tabKind({
  kind: 'note',
  title: 'Note',
  component: createTextPane('# Lantern keeper', [readingTheme]),
})

const openTab = async (kindId: string, path: string): Promise<HTMLElement> => {
  const kind = kinds.get(kindId)
  if (!kind) throw new Error(`no tab kind ${kindId} was registered`)
  const state = kind.open(path, `tab-${apps.length}`, undefined)
  const element = document.createElement('div')
  document.body.append(element)
  const app = createApp({ render: () => h(kind.pane, { state }) })
  apps.push(app)
  app.mount(element)
  for (let tick = 0; tick < 3; tick += 1) await nextTick()
  return element
}

const hasScrollerRule = (sheet: CSSStyleSheet): boolean =>
  [...sheet.cssRules].some(
    (rule) => rule instanceof CSSStyleRule && rule.selectorText.includes('.cm-scroller'),
  )

/** How many sheets of the pane carry the rules of a code editor; the last of them wins. */
const countEditorSheets = (pane: HTMLElement): number => {
  const root = pane.querySelector('[data-plugin-id]')?.shadowRoot
  if (!root) throw new Error('the pane drew no shadow root')
  if (!root.querySelector('.cm-scroller')) throw new Error('the pane drew no code editor')
  return root.adoptedStyleSheets.filter(hasScrollerRule).length
}

const COPIED_RULES =
  'the pane also holds a copy of the code editor rules the saved search drew into the window, and that copy, adopted after the sheet of its own editor, puts back the monospace face and the line highlight its theme clears'

afterEach(() => {
  for (const app of apps.splice(0)) app.unmount()
  document.body.replaceChildren()
})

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
