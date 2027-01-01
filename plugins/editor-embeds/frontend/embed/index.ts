import { EditorView } from '@codemirror/view'
import { editorNotePath, type EditorWidget, type HostServices } from '@numen/plugin-sdk'
import { ancestors } from './model/projection'
import { EmbeddedNote } from './model/widget'

const syntax = /^!\[\[([^\][\n]+)\]\]$/u

export function createEmbed(host: HostServices): EditorWidget {
  return {
    node: 'Image',
    display: 'block',
    canRender: (input) => syntax.test(input.source),
    create: (state, node) => {
      const text = state.sliceDoc(node.from + 3, node.to - 2)
      const separator = text.indexOf('#')
      const name = separator < 0 ? text : text.slice(0, separator)
      const section = separator < 0 ? '' : text.slice(separator + 1).trim()
      const chain = [...state.facet(ancestors), state.facet(editorNotePath)]
      return new EmbeddedNote(host, { name: name.trim(), section, chain }, state.readOnly)
    },
  }
}

export const embedTheme = EditorView.baseTheme({
  '.cm-embed': {
    display: 'flex',
    flexDirection: 'column',
    minHeight: '2rem',
    borderInlineStart: '0.15rem solid var(--numen-rule)',
    '--editor-lead': '0rem',
    '--editor-room-above': '0rem',
    '--editor-room-below': '0rem',
    '--editor-margin': '0.5rem',
  },
  '.cm-embed .cm-editor': { height: 'auto' },
})
