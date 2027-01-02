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
    '.cm-line.cm-callout-warning': {
      backgroundColor: 'var(--numen-caution-bg)',
      color: 'var(--numen-caution-fg)',
      borderColor: 'var(--numen-caution-fg)',
    },
    '.cm-line.cm-callout-danger': {
      backgroundColor: 'var(--numen-alarm-bg)',
      color: 'var(--numen-alarm)',
      borderColor: 'var(--numen-alarm)',
    },
    '.cm-callout-warning .cm-callout-title, .cm-callout-danger .cm-callout-title': {
      color: 'inherit',
    },
    'button.cm-callout-title': { cursor: 'pointer' },
  }),
]
