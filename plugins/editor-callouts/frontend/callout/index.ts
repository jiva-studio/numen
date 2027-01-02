import { EditorView } from '@codemirror/view'
import { calloutState } from './model/callouts'

export const callouts = [
  calloutState,
  EditorView.baseTheme({
    '.cm-line.cm-callout': {
      backgroundColor: 'var(--numen-raised)',
      fontStyle: 'normal',
      fontWeight: '600',
    },
    '.cm-callout-title': {
      color: 'var(--numen-accent)',
      background: 'transparent',
      border: 'none',
      font: 'inherit',
      fontWeight: 'bold',
      padding: '0',
    },
    'button.cm-callout-title': { cursor: 'pointer' },
  }),
]
