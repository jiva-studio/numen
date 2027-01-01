import { EditorState } from '@codemirror/state'
import { EditorView, showPanel } from '@codemirror/view'
import { createNamedIcon } from '@numen/ui'
import { h, render } from 'vue'
import { editorNotePath } from '@numen/plugin-sdk'
import { t } from '../lib/t'

const theme = EditorView.baseTheme({
  '.cm-panels-top:has(> .cm-image-insert)': {
    border: 'none',
    background: 'transparent',
  },
  '.cm-image-insert': {
    position: 'absolute',
    insetBlockStart: 'calc(var(--editor-lead, 6rem) / 2 - 1rem)',
    insetInlineEnd: 'var(--numen-gutter)',
    display: 'grid',
    placeItems: 'center',
    inlineSize: '2.75rem',
    blockSize: '2.75rem',
    border: 'none',
    background: 'transparent',
    color: 'var(--numen-ink)',
    cursor: 'pointer',
  },
  '.cm-editor .cm-image-insert': { display: 'none' },
})

export function createImagePicker(choose: (view: EditorView) => void) {
  const icon = createNamedIcon('image-plus')
  function createPanel(view: EditorView) {
    const button = view.dom.ownerDocument.createElement('button')
    button.className = 'cm-image-insert'
    button.type = 'button'
    button.setAttribute('aria-label', t('command.insert'))
    button.addEventListener('click', () => choose(view))
    render(h(icon, { size: 22 }), button)
    return { dom: button, top: true, destroy: () => render(null, button) }
  }

  return [
    theme,
    showPanel.compute([editorNotePath, EditorState.readOnly, EditorView.editable], (state) =>
      state.facet(editorNotePath) && !state.readOnly && state.facet(EditorView.editable)
        ? createPanel
        : null,
    ),
  ]
}
