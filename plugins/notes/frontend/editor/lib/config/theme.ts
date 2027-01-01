/**
 * What the editor is styled with. Every colour is a token, and the `--editor-`
 * names belong to this file.
 *
 * The embedder sets these on the element that hosts the editor:
 * - `--editor-measure`, the maximum width of the text column;
 * - `--editor-lead`, the space above the first line;
 * - `--editor-margin`, the space on either side of the column and its gutter;
 * - `--editor-room-above` and `--editor-room-below`, how much of the editor the
 *   embedder draws over: the caret is scrolled clear of it, and the text ends
 *   above the second;
 * - `--editor-block-gutter`, the space on either side of a table, a rule
 *   and a fenced block.
 */
import { EditorView } from '@codemirror/view'

export const theme = EditorView.theme({
  '&': {
    '--editor-mark': 'var(--numen-syntax-mark)',
    '--editor-link': 'var(--numen-ring)',
    '--editor-marker': 'var(--numen-edge-label)',
    '--editor-code-bg': 'var(--numen-code-bg)',
    '--editor-head-bg': 'var(--numen-table-head-bg)',
    '--editor-mono':
      "ui-monospace, SFMono-Regular, 'SF Mono', Menlo, Consolas, 'Liberation Mono', monospace",
    '--editor-cell-padding': '4px 8px',
    '--editor-grow': '16px',
    '--editor-block-gap': '0.6em',
    /* The space above the first line. */
    '--editor-room': '0.5rem',
    /* How thick a quotation's rule is, and how much of the gutter it takes. */
    '--editor-quote-rule': '3px',
    '--editor-quote-room': '0.5rem',

    '--editor-keyword': 'var(--numen-syntax-keyword)',
    '--editor-name': 'var(--numen-syntax-name)',
    '--editor-type': 'var(--numen-syntax-type)',
    '--editor-string': 'var(--numen-syntax-string)',
    '--editor-number': 'var(--numen-syntax-number)',
    '--editor-comment': 'var(--numen-syntax-comment)',
    '--editor-punctuation': 'var(--numen-syntax-punctuation)',

    color: 'var(--numen-ink)',
    backgroundColor: 'transparent',
    fontFamily: 'var(--numen-editor-font-family, var(--numen-font-sans))',
    fontSize: 'var(--numen-editor-font-size)',
    lineHeight: 'var(--numen-editor-line-height)',
  },
  '&.cm-editor': { height: '100%' },
  '&.cm-focused': { outline: 'none' },
  /* The text is centred within the available width; a measure narrower than that
     width leaves equal space on both sides. */
  '.cm-scroller': {
    fontFamily: 'inherit',
    lineHeight: 'inherit',
    justifyContent: 'center',
    paddingInline: 'var(--editor-margin, 0)',
    scrollPaddingTop: 'var(--editor-room-above, auto)',
    scrollPaddingBottom: 'var(--editor-room-below, auto)',
  },
  /* The prose starts near the top of its box and keeps the gutter's space below
     it, so the last line can be scrolled clear of the edge. */
  '.cm-content': {
    caretColor: 'var(--numen-ink)',
    paddingTop: 'var(--editor-lead, var(--editor-room))',
    paddingBottom: 'var(--editor-room-below, var(--numen-gutter))',
    maxWidth: 'var(--editor-measure, none)',
  },
  '&.cm-editor .cm-gutters, &.cm-editor .cm-gutters.cm-gutters-before, &.cm-editor .cm-gutters.cm-gutters-after':
    {
      maxWidth: 'var(--editor-measure, none)',
      backgroundColor: 'transparent',
      border: 'none',
      color: 'var(--numen-hushed)',
      fontFamily: 'var(--editor-mono)',
    },
  '.cm-lineNumbers': {
    minWidth: '3ch',
    fontVariantNumeric: 'tabular-nums',
  },
  '.cm-lineNumbers .cm-gutterElement': {
    padding: '0 0.5rem 0 0.75rem',
    fontSize: '0.8em',
    lineHeight: 'calc(var(--numen-editor-line-height) / 0.8)',
    userSelect: 'none',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-gap': {
    paddingTop: 'calc(var(--editor-block-gap) * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-1': {
    lineHeight: 'calc(1.75 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-2': {
    lineHeight: 'calc(1.5 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-3': {
    lineHeight: 'calc(1.3 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-4': {
    lineHeight: 'calc(1.15 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-5': {
    lineHeight: 'calc(1.05 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-heading-6': {
    lineHeight: 'calc(1 * 1.3 * 1.25)',
  },
  '.cm-lineNumbers .cm-gutterElement.cm-gutter-code-first': {
    paddingTop: '4px',
  },
  '&.cm-editor .cm-activeLineGutter': {
    backgroundColor: 'transparent',
    color: 'var(--numen-ink)',
  },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--numen-ink)' },
  '.cm-line': { padding: '0 var(--numen-gutter)' },
  '.cm-placeholder': { color: 'var(--numen-edge-label)' },
  /* The editor draws a buffer either side of replaced content and measures it
     for cursor coordinates. Its margin box is a point on the baseline, so the
     line stands as tall as its text in any font, and its own box is that text's
     height. */
  '.cm-widgetBuffer': { verticalAlign: 'baseline', height: '1em', marginTop: '-1em' },
  /* Selection, the one colour selected text is painted with anywhere. The base
     theme is told neither light nor dark, so it paints a light ground under
     text this one keeps on either, with a rule of the same weight as these; the
     editor's own class in front makes these weigh more, whichever style sheet
     comes last. */
  '.cm-editor&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': {
    backgroundColor: 'var(--numen-selection)',
  },
  '.cm-editor&:not(.cm-focused) > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': {
    backgroundColor: 'var(--numen-selection-away)',
  },
  /* A text that is only read never has the focus, and its selection is no weaker for it. */
  '.cm-editor&.cm-reading:not(.cm-focused) > .cm-scroller > .cm-selectionLayer .cm-selectionBackground':
    {
      backgroundColor: 'var(--numen-selection)',
    },
  '.cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'var(--numen-selection)',
  },

  '.cm-activeLine': { backgroundColor: 'var(--numen-editor-active-line, transparent)' },
  '.cm-specialChar': { color: 'var(--editor-mark)' },
  '.cm-selectionMatch': { backgroundColor: 'var(--numen-selection-match)' },

  /* A heading is set by its level, and nothing else about it changes. */
  '.cm-heading': {
    fontWeight: '600',
    lineHeight: '1.3',
    paddingTop: 'var(--editor-block-gap)',
  },
  '.cm-heading-1': { fontSize: '1.75em' },
  '.cm-heading-2': { fontSize: '1.5em' },
  '.cm-heading-3': { fontSize: '1.3em' },
  '.cm-heading-4': { fontSize: '1.15em' },
  '.cm-heading-5': { fontSize: '1.05em' },
  '.cm-heading-6': { fontSize: '1em' },

  /* The first line has no space above it, so it takes no gap. */
  '.cm-content > .cm-line:first-child': { paddingTop: '0' },

  '.cm-strong': { fontWeight: '600' },
  '.cm-em': { fontStyle: 'italic' },
  '.cm-strike': { textDecoration: 'line-through', opacity: '0.7' },
  '.cm-link': { color: 'var(--editor-link)', textDecoration: 'underline' },
  /* An address that stands for itself has the colour of the link and not of its syntax. */
  '.cm-address, .cm-address *': { color: 'var(--editor-link)' },
  /* A wikilink is one link: its brackets, and the target of an alias, are muted inside it. */
  '.cm-wikilink': {
    color: 'var(--editor-link)',
    textDecoration: 'underline',
    cursor: 'pointer',
  },
  '.cm-wikilink .cm-wikilink-mark, .cm-wikilink-mark': {
    color: 'var(--editor-mark)',
  },

  /* Bracket matching, in the selection and alarm tokens. */
  '&.cm-focused .cm-matchingBracket, .cm-matchingBracket': {
    backgroundColor: 'var(--numen-selection-match)',
  },
  '&.cm-focused .cm-nonmatchingBracket, .cm-nonmatchingBracket': {
    backgroundColor: 'var(--numen-alarm-bg)',
  },

  /* The completion list is drawn as the menus of the interface are. */
  '.cm-tooltip': {
    backgroundColor: 'var(--numen-raised)',
    color: 'var(--numen-ink)',
    border: '1px solid var(--numen-panel-border)',
    borderRadius: 'var(--numen-radius)',
    boxShadow: 'var(--numen-panel-shadow)',
    fontFamily: 'var(--numen-font-sans)',
    fontSize: 'var(--numen-font-size)',
    overflow: 'hidden',
  },
  '.cm-tooltip.cm-tooltip-autocomplete': {
    fontSize: 'var(--numen-editor-font-size, var(--numen-font-size))',
  },
  '.cm-tooltip.cm-tooltip-autocomplete > ul': {
    fontFamily: 'inherit',
    padding: '0.375rem',
  },
  '.cm-tooltip.cm-tooltip-autocomplete > ul > li': {
    display: 'flex',
    alignItems: 'center',
    color: 'var(--numen-ink)',
    padding: '0.125rem 0.5rem',
    borderRadius: 'var(--numen-radius)',
  },
  '.cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]': {
    backgroundColor: 'var(--numen-bubble-bg)',
    color: 'var(--numen-ink)',
  },
  '.cm-tooltip-autocomplete .cm-completionMatchedText': {
    textDecoration: 'none',
    fontWeight: '600',
    backgroundColor: 'var(--numen-highlight)',
    borderRadius: '2px',
  },
  '.cm-tooltip-autocomplete .cm-completionDetail': {
    marginLeft: 'auto',
    paddingLeft: '1em',
  },
  '.cm-tooltip-autocomplete .cm-completionDetail, .cm-tooltip-autocomplete .cm-completionIcon': {
    color: 'var(--numen-hushed)',
    fontStyle: 'normal',
  },
  '.cm-tooltip.cm-completionInfo': {
    color: 'var(--numen-ink)',
    backgroundColor: 'var(--numen-raised)',
  },

  '.cm-code-inline': {
    fontFamily: 'var(--editor-mono)',
    fontSize: '0.9em',
    backgroundColor: 'var(--editor-code-bg)',
    borderRadius: 'var(--numen-radius)',
    padding: '1px 4px',
  },

  /* A fenced block is one slab: every line takes the code background, and the
     first and last lines round its corners. */
  '.cm-code': {
    fontFamily: 'var(--editor-mono)',
    fontSize: '0.9em',
    backgroundColor: 'var(--editor-code-bg)',
    marginInline: 'var(--editor-block-gutter, 0)',
    padding: '0 8px',
  },
  '.cm-code-first': {
    paddingTop: '4px',
    borderTopLeftRadius: 'var(--numen-radius)',
    borderTopRightRadius: 'var(--numen-radius)',
  },
  '.cm-code-last': {
    paddingBottom: '4px',
    borderBottomLeftRadius: 'var(--numen-radius)',
    borderBottomRightRadius: 'var(--numen-radius)',
  },

  '.cm-quote': {
    borderLeft: 'var(--editor-quote-rule) solid var(--numen-ring)',
    marginLeft: 'calc(var(--numen-gutter) - var(--editor-quote-room))',
    paddingLeft: 'calc(var(--editor-quote-room) - var(--editor-quote-rule))',
    color: 'var(--numen-ink)',
    fontStyle: 'italic',
  },

  '.cm-bullet': { color: 'var(--editor-marker)' },

  '.cm-rule': {
    display: 'flex',
    alignItems: 'center',
    minHeight: 'calc(var(--numen-editor-line-height) * 1em)',
    padding: '0 var(--editor-block-gutter, 0)',
  },
  '.cm-rule hr': {
    width: '100%',
    border: 'none',
    borderTop: '1px solid var(--numen-rule)',
    margin: '0',
  },

  '.cm-render-error': { whiteSpace: 'pre-wrap' },
  '.cm-picture img': {
    display: 'block',
    maxWidth: '100%',
    borderRadius: 'var(--numen-radius)',
  },
  /* A stretch something other than the reader is about to change. The words
     that arrive in it fade up on the product's own keyframes. */
  '.cm-changing': {
    backgroundColor: 'var(--numen-highlight)',
    borderRadius: 'var(--numen-radius)',
  },

  '.cm-picture-lost': {
    height: '2em',
    border: '1px dashed var(--numen-rule)',
    borderRadius: 'var(--numen-radius)',
  },

  /* A table is drawn where its pipes were, and typed into cell by cell. The
     two edges it can grow along carry the button that grows it. */
  '.cm-table': {
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) var(--editor-grow)',
    gridTemplateRows: 'auto var(--editor-grow)',
    gap: '2px',
    padding: 'var(--editor-block-gap) var(--editor-block-gutter, 0)',
  },
  '.cm-table table': {
    gridColumn: '1',
    gridRow: '1',
    borderCollapse: 'collapse',
    width: '100%',
    fontSize: '1em',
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
  '.cm-add-column': { gridColumn: '2', gridRow: '1' },
  '.cm-add-row': { gridColumn: '1', gridRow: '2' },
  '.cm-table:hover .cm-add-column, .cm-table:hover .cm-add-row': { opacity: '1' },
  '.cm-add-column:hover, .cm-add-row:hover': {
    borderColor: 'var(--numen-rule)',
    color: 'var(--numen-ink)',
  },
  '.cm-table th, .cm-table td': {
    border: '1px solid var(--numen-rule)',
    padding: 'var(--editor-cell-padding)',
    textAlign: 'start',
    verticalAlign: 'top',
  },
  '.cm-table th': { backgroundColor: 'var(--editor-head-bg)', fontWeight: '600' },
  '.cm-table .cm-cell:focus': { outline: 'none' },
})
