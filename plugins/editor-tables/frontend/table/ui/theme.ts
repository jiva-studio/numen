import { EditorView } from '@codemirror/view'

export const theme = EditorView.baseTheme({
  '.cm-table': {
    '--editor-head-bg': 'var(--numen-table-head-bg)',
    '--editor-cell-padding': '0.25rem 0.5rem',
    '--editor-grow': '1rem',
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr)',
    gridTemplateRows: 'auto var(--editor-grow)',
    gap: '0.125rem',
    padding: 'var(--editor-block-gap) 0',
  },
  '.cm-table-body': {
    display: 'grid',
    gridTemplateColumns: '1fr var(--editor-grow)',
    gap: '0.125rem',
  },
  '.cm-table table': {
    borderCollapse: 'collapse',
    width: '100%',
    fontSize: '1em',
    overflowWrap: 'anywhere',
  },
  '.cm-add-column, .cm-add-row': {
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    border: '1px solid transparent',
    borderRadius: 'var(--numen-radius)',
    background: 'transparent',
    color: 'var(--editor-marker)',
    cursor: 'pointer',
    font: 'inherit',
    lineHeight: '1',
    opacity: '0',
    padding: '0',
    transition: 'opacity var(--numen-motion-hover) var(--numen-easing)',
  },
  '.cm-add-row': {
    marginInlineStart: 'var(--editor-block-gutter, 0)',
    marginInlineEnd: 'calc(var(--editor-block-gutter, 0) + var(--editor-grow) + 0.125rem)',
  },
  '.cm-table:hover .cm-add-column, .cm-table:hover .cm-add-row': { opacity: '1' },
  '@media (hover: none), (pointer: coarse)': {
    '.cm-table': { '--editor-grow': '2rem' },
    '.cm-add-column, .cm-add-row': { opacity: '1' },
  },
  '.cm-add-column:hover, .cm-add-row:hover': {
    borderColor: 'var(--numen-rule)',
    color: 'var(--numen-ink)',
  },
  '.cm-table th, .cm-table td': {
    border: '1px solid var(--numen-rule)',
    boxSizing: 'content-box',
    minWidth: '6ch',
    height: '1lh',
    padding: 'var(--editor-cell-padding)',
    textAlign: 'start',
    verticalAlign: 'top',
  },
  '.cm-table th': { backgroundColor: 'var(--editor-head-bg)', fontWeight: '600' },
  '.cm-table .cm-cell:focus': { outline: 'none' },
})
