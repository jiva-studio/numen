/**
 * A timestamp for every transcript line, and the line currently playing.
 *
 * The timestamps are in the gutter and can be clicked to seek. The caller decides
 * which line is current and whether the view scrolls to keep it visible.
 */
import { doc, win } from '@numen/ui'
import { StateEffect, StateField, type Extension } from '@codemirror/state'
import { Decoration, EditorView, GutterMarker, ViewPlugin, gutter } from '@codemirror/view'
import type { TimeGutterState } from './timeGutterState'

const NOTHING: TimeGutterState = { times: [], current: -1, isFollowing: false }

const setTimeGutterState = StateEffect.define<TimeGutterState>()

const timeGutterField = StateField.define<TimeGutterState>({
  create: () => NOTHING,
  update: (was, transaction) => {
    for (const effect of transaction.effects) if (effect.is(setTimeGutterState)) return effect.value
    return was
  },
})

/** The current line. It is drawn in the accent colour without a fill. */
const currentLine = Decoration.line({ class: 'cm-current' })

const currentLineMarks = EditorView.decorations.compute([timeGutterField, 'doc'], (state) => {
  const lineIndex = state.field(timeGutterField).current
  if (lineIndex < 0 || lineIndex >= state.doc.lines) return Decoration.none
  return Decoration.set([currentLine.range(state.doc.line(lineIndex + 1).from)])
})

interface TimeOptions {
  readonly text: string
  readonly at: number
  readonly isCurrent: boolean
  readonly goToLine: (line: number) => void
}

/** One time in the gutter. It is clicked to go to the line it relies on. */
class Time extends GutterMarker {
  override elementClass: string
  readonly text: string
  readonly at: number
  readonly isCurrent: boolean
  readonly goToLine: (line: number) => void

  constructor(options: TimeOptions) {
    super()
    this.text = options.text
    this.at = options.at
    this.isCurrent = options.isCurrent
    this.goToLine = options.goToLine
    this.elementClass = options.isCurrent ? 'cm-current' : ''
  }

  override eq(other: Time): boolean {
    return other.text === this.text && other.at === this.at && other.isCurrent === this.isCurrent
  }

  override toDOM(): Node {
    const mark = doc.createElement('button')
    mark.type = 'button'
    mark.className = 'cm-time'
    // The gutter holds one of these for every line on screen, and the tab key
    // walks past all of them to the words.
    mark.tabIndex = -1
    mark.textContent = this.text
    mark.addEventListener('mousedown', (event) => {
      event.preventDefault()
      this.goToLine(this.at)
    })
    return mark
  }
}

const createTimeGutterExtension = (goToLine: (line: number) => void): Extension =>
  gutter({
    class: 'cm-times',
    lineMarker: (view, line) => {
      const lineIndex = view.state.doc.lineAt(line.from).number - 1
      const { times: all, current } = view.state.field(timeGutterField)
      const text = all[lineIndex]
      return text === undefined
        ? null
        : new Time({ text, at: lineIndex, isCurrent: lineIndex === current, goToLine })
    },
    lineMarkerChange: (update) =>
      update.startState.field(timeGutterField) !== update.state.field(timeGutterField),
  })

/* The gutter takes the width of the longest time, so an hour in and a
   minute in line up. A time is set on the baseline of its line's first row:
   the gutter element keeps the line's font and line height, and only the time
   inside it is smaller. */
const timeGutterTheme = EditorView.theme({
  '.cm-gutters': {
    backgroundColor: 'transparent',
    border: 'none',
    color: 'inherit',
  },
  '.cm-times': {
    minWidth: '3.5ch',
    fontVariantNumeric: 'tabular-nums',
  },
  '.cm-times .cm-gutterElement': {
    textAlign: 'right',
    padding: '0 0.5rem 0 0',
  },
  '.cm-time': {
    padding: '0',
    border: '0',
    background: 'none',
    color: 'var(--numen-hushed)',
    font: 'inherit',
    fontSize: '0.85em',
    verticalAlign: 'baseline',
    cursor: 'pointer',
    userSelect: 'none',
  },
  '.cm-time:focus-visible': { outline: 'none' },
  '.cm-current, .cm-current .cm-time': {
    color: 'var(--numen-accent)',
  },
})

/** The times of one editor, and what puts them there. */
export interface TimeGutter {
  readonly extension: Extension
  /** What the editor shows now. */
  show(state: TimeGutterState): void
  /** Centres the current line in the view once. */
  scrollToCurrent(): void
}

const isSame = (one: TimeGutterState, two: TimeGutterState): boolean =>
  one.current === two.current &&
  one.isFollowing === two.isFollowing &&
  one.times.length === two.times.length &&
  one.times.every((text, index) => text === two.times[index])

const USER_SCROLL_WINDOW_MS = 300

const isCurrentOutOfView = (view: EditorView, current: number): boolean => {
  if (current < 0 || current >= view.state.doc.lines) return false
  const block = view.lineBlockAt(view.state.doc.line(current + 1).from)
  const { scrollTop, clientHeight } = view.scrollDOM
  return block.bottom <= scrollTop || block.top >= scrollTop + clientHeight
}

/** Tells for each scroll of `dom` whether the person made it by the wheel, a touch or a pressed scroll bar; returns how to stop. */
function watchUserScroll(dom: HTMLElement, onScroll: (isUser: boolean) => void): () => void {
  let lastInput = Number.NEGATIVE_INFINITY
  let isPressed = false
  const onInput = (event: Event) => {
    lastInput = event.timeStamp
  }
  const onPointerDown = (event: PointerEvent) => {
    if (event.target !== dom) return
    isPressed = true
    lastInput = event.timeStamp
  }
  const onPointerUp = () => {
    isPressed = false
  }
  const onScrollEvent = (event: Event) => {
    onScroll(isPressed || event.timeStamp - lastInput < USER_SCROLL_WINDOW_MS)
  }
  dom.addEventListener('wheel', onInput, { passive: true })
  dom.addEventListener('touchmove', onInput, { passive: true })
  dom.addEventListener('pointerdown', onPointerDown)
  dom.addEventListener('scroll', onScrollEvent)
  win.addEventListener('pointerup', onPointerUp)
  return () => {
    dom.removeEventListener('wheel', onInput)
    dom.removeEventListener('touchmove', onInput)
    dom.removeEventListener('pointerdown', onPointerDown)
    dom.removeEventListener('scroll', onScrollEvent)
    win.removeEventListener('pointerup', onPointerUp)
  }
}

export function createTimeGutter(
  goToLine: (line: number) => void,
  onScrollAway: () => void,
): TimeGutter {
  let view: EditorView | null = null

  // What was last shown. An editor drawn again — a tab moved, a pane split —
  // is a new editor attachPlugin none of it, and is given it as it attaches.
  let last: TimeGutterState | null = null

  const attachPlugin = ViewPlugin.define((got) => {
    view = got
    if (last) {
      const lastTime = last
      queueMicrotask(() => {
        // A re-created editor receives the state of the previous one and stays at its
        // current position: nothing played while it was being created.
        if (view === got) applyState(lastTime, false)
      })
    }
    const stopWatching = watchUserScroll(got.scrollDOM, (isUser) => {
      if (isUser && last && isCurrentOutOfView(got, last.current)) onScrollAway()
    })
    return {
      destroy: () => {
        stopWatching()
        if (view === got) view = null
      },
    }
  })

  // put shows what is given. It moves the view only where it may: the line to
  // keep in sight has to be one the document has, following has to be on, and
  // one of the two has to have changed.
  const applyState = (state: TimeGutterState, may: boolean) => {
    last = state
    if (!view) return
    const was = view.state.field(timeGutterField)
    if (isSame(was, state)) return
    const effects: (StateEffect<TimeGutterState> | ReturnType<typeof EditorView.scrollIntoView>)[] =
      [setTimeGutterState.of(state)]
    const isMoved = state.current !== was.current || state.isFollowing !== was.isFollowing
    if (
      may &&
      state.isFollowing &&
      isMoved &&
      state.current >= 0 &&
      state.current < view.state.doc.lines
    ) {
      const { from } = view.state.doc.line(state.current + 1)
      effects.push(EditorView.scrollIntoView(from, { y: 'center' }))
    }
    view.dispatch({ effects })
  }

  const show = (state: TimeGutterState) => applyState(state, true)

  const scrollToCurrent = () => {
    if (!view) return
    const { current } = view.state.field(timeGutterField)
    if (current < 0 || current >= view.state.doc.lines) return
    const { from } = view.state.doc.line(current + 1)
    view.dispatch({ effects: [EditorView.scrollIntoView(from, { y: 'center' })] })
  }

  return {
    extension: [
      timeGutterField,
      currentLineMarks,
      createTimeGutterExtension(goToLine),
      timeGutterTheme,
      attachPlugin,
    ],
    show,
    scrollToCurrent: scrollToCurrent,
  }
}
