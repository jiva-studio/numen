import { EditorView } from '@codemirror/view'
import { editorNotePath, type EditorWidget, type HostServices } from '@numen/plugin-sdk'
import { ancestors } from './model/projection'
import { EmbeddedNote } from './model/widget'

const syntax = /^!\[\[([^\][\n]+)\]\]$/u
const imageSuffix = /\.(?:png|jpe?g|gif|webp|svg|avif|bmp|ico|tiff?|heic|heif)$/iu

function readTarget(source: string) {
  const text = source.slice(3, -2)
  const alias = text.indexOf('|')
  const target = alias < 0 ? text : text.slice(0, alias)
  const separator = target.indexOf('#')
  const name = separator < 0 ? target : target.slice(0, separator)
  const section = separator < 0 ? '' : target.slice(separator + 1).trim()
  return { name: name.trim(), section }
}

export function createEmbed(host: HostServices): EditorWidget {
  return {
    node: 'Image',
    display: 'block',
    canRender: (input) =>
      syntax.test(input.source) && !imageSuffix.test(readTarget(input.source).name),
    create: (state, node) => {
      const target = readTarget(state.sliceDoc(node.from, node.to))
      const chain = [...state.facet(ancestors), state.facet(editorNotePath)]
      return new EmbeddedNote(host, { ...target, chain }, state.readOnly)
    },
  }
}

export const embedTheme = EditorView.baseTheme({
  '.cm-embed': {
    display: 'flex',
    flexDirection: 'column',
    minHeight: '2rem',
    '--editor-lead': '0rem',
    '--editor-room-above': '0rem',
    '--editor-room-below': '0rem',
    '--editor-margin': '0.5rem',
  },
  '.cm-embed .cm-editor': { height: 'auto' },
})
