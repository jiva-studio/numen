/**
 * Everything the editor is, as one extension.
 *
 * Live preview is a facet of the configuration, so it can be turned off
 * without the editor being built again; with it off what is left is markdown
 * with its syntax coloured.
 */
import { browserClock, doc } from '@numen/ui'
import { history, historyKeymap, defaultKeymap } from '@codemirror/commands'
import { bracketMatching, indentUnit, syntaxHighlighting, syntaxTree } from '@codemirror/language'
import {
  type Extension,
  type Range,
  Compartment,
  EditorState,
  RangeSet,
  StateField,
} from '@codemirror/state'
import {
  type KeyBinding,
  EditorView,
  GutterMarker,
  drawSelection,
  gutterLineClass,
  highlightActiveLine,
  keymap,
  lineNumberWidgetMarker,
  lineNumbers,
  placeholder,
  rectangularSelection,
} from '@codemirror/view'
import { t } from '../../lib/t'
import { editorLivePreview } from '@numen/plugin-sdk'
import { follow } from '../lib/extensions/follow'
import { createPageTooltips } from './pageTooltips'
import { escapeKeyBinding, restoreTabCapture, tabCapture, tabKeyBinding } from './tabCapture'
import {
  pendingChange,
  changeMarks,
  createPacePlugin,
  type EditorChange,
} from '../lib/change/change'
import { highlighting } from '../lib/config/highlight'
import { createProseExtension } from '../lib/config/prose'
import { live, sourceWikilinks, wholeLines } from './live/live'
import { reading } from './live/reading'
import { measureInView } from './measureInView'
import { scrollRoom } from './scrollRoom'
import { titleInView } from './titleInView'
import { renderBracketMatch } from '../lib/live/wikilinks'
import { HEADING } from '../lib/live/styles'
import { saveHandler } from '../lib/outside'
import { theme } from '../lib/config/theme'

/** What can be changed without the editor being built again. */
export const previewCompartment = new Compartment()
export const editableCompartment = new Compartment()
export const changeCompartment = new Compartment()
export const extensionsCompartment = new Compartment()
export const proseCompartment = new Compartment()
export const wrapCompartment = new Compartment()
export const lineNumbersCompartment = new Compartment()
export const tabSizeCompartment = new Compartment()

export interface Settings {
  readonly isLivePreview?: boolean | undefined
  readonly readonly?: boolean | undefined
  readonly placeholder?: string | undefined
  readonly name?: string | undefined
  readonly describedBy?: string | undefined
  readonly change?: EditorChange | null | undefined
  readonly extensions?: Extension | undefined
  readonly prose?: Extension | undefined
  readonly softWrap?: boolean | undefined
  readonly lineNumbers?: boolean | undefined
  readonly tabSize?: number | undefined
}

/** How a link is opened: by a click with Ctrl or Cmd, and by a tap in a text that is only read. */
const links: Extension = [follow, reading]

export const createPreviewExtension = (isOn: boolean): Extension =>
  isOn ? [wholeLines, live, links] : [editorLivePreview.of(false), sourceWikilinks]

export const showChange = (change: EditorChange | null): Extension => pendingChange.of(change)

export const createEditableExtension = (isOn: boolean): Extension => [
  EditorView.editable.of(isOn),
  EditorState.readOnly.of(!isOn),
  isOn ? [] : EditorView.editorAttributes.of({ class: 'cm-reading' }),
]

export const getWrapExtension = (softWrap: boolean): Extension =>
  softWrap ? EditorView.lineWrapping : []

class BlockLineNumberMarker extends GutterMarker {
  constructor(readonly label: string) {
    super()
  }

  override eq(other: BlockLineNumberMarker): boolean {
    return this.label === other.label
  }

  override toDOM(): Node {
    return doc.createTextNode(this.label)
  }
}

class LineClassMarker extends GutterMarker {
  constructor(override readonly elementClass: string) {
    super()
  }

  override eq(other: LineClassMarker): boolean {
    return this.elementClass === other.elementClass
  }
}

function buildGutterLineClasses(state: EditorState): RangeSet<GutterMarker> {
  const markers: Range<GutterMarker>[] = []
  syntaxTree(state).iterate({
    enter: (node) => {
      const heading = HEADING.exec(node.name)
      if (heading) {
        const line = state.doc.lineAt(node.from)
        const gap = line.from > 0 ? ' cm-gutter-gap' : ''
        markers.push(
          new LineClassMarker(`cm-gutter-heading cm-gutter-heading-${heading[1]}${gap}`).range(
            line.from,
          ),
        )
        return false
      }
      if (node.name === 'FencedCode') {
        const line = state.doc.lineAt(node.from)
        markers.push(new LineClassMarker('cm-gutter-code-first').range(line.from))
        return false
      }
      return true
    },
  })
  return RangeSet.of(markers, true)
}

const gutterLineClasses = StateField.define<RangeSet<GutterMarker>>({
  create: buildGutterLineClasses,
  update: (current, tr) =>
    tr.docChanged || syntaxTree(tr.startState) !== syntaxTree(tr.state)
      ? buildGutterLineClasses(tr.state)
      : current,
  provide: (field) => gutterLineClass.from(field),
})

export const getLineNumbersExtension = (show: boolean): Extension =>
  show
    ? [
        lineNumbers(),
        gutterLineClasses,
        lineNumberWidgetMarker.of(
          (view, _widget, block) =>
            new BlockLineNumberMarker(String(view.state.doc.lineAt(block.from).number)),
        ),
      ]
    : []

export const getTabSizeExtension = (tabSize: number): Extension => {
  const size = Math.max(1, Math.trunc(tabSize))
  return [EditorState.tabSize.of(size), indentUnit.of(' '.repeat(size))]
}

/**
 * The chord that requests an immediate save, handled by the code that hosts the
 * editor. It is handled here, so the letter is not inserted and
 * the page's own handling of the chord does not run.
 */
const saveKeyBinding: KeyBinding = {
  key: 'Mod-s',
  run: (view) => {
    view.state.facet(saveHandler)()
    return true
  },
}

const getLayout = (settings: Settings): Extension[] => [
  wrapCompartment.of(getWrapExtension(settings.softWrap ?? true)),
  lineNumbersCompartment.of(getLineNumbersExtension(settings.lineNumbers ?? false)),
  tabSizeCompartment.of(getTabSizeExtension(settings.tabSize ?? 2)),
]

const getAccessibility = (settings: Settings): Extension =>
  EditorView.contentAttributes.of(() => ({
    'aria-label': settings.name ?? t('editor.name'),
    ...(settings.describedBy ? { 'aria-describedby': settings.describedBy } : {}),
  }))

export const setup = (settings: Settings = {}): Extension => [
  history(),
  drawSelection(),
  measureInView,
  scrollRoom,
  titleInView,
  highlightActiveLine(),
  rectangularSelection(),
  createPageTooltips(),
  bracketMatching({ renderMatch: renderBracketMatch }),
  ...getLayout(settings),
  tabCapture,
  restoreTabCapture,
  keymap.of([saveKeyBinding, escapeKeyBinding, ...defaultKeymap, ...historyKeymap, tabKeyBinding]),
  proseCompartment.of(settings.prose ?? createProseExtension()),
  syntaxHighlighting(highlighting),
  theme,
  placeholder(settings.placeholder ?? ''),
  getAccessibility(settings),
  changeMarks,
  createPacePlugin(browserClock),
  previewCompartment.of(createPreviewExtension(settings.isLivePreview ?? true)),
  editableCompartment.of(createEditableExtension(!settings.readonly)),
  changeCompartment.of(showChange(settings.change ?? null)),
  extensionsCompartment.of(settings.extensions ?? []),
]
