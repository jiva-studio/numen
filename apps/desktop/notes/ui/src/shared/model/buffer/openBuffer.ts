/**
 * One file open in an editor: it is read, written once the edits pause, followed to a new path, and
 * kept open while its text could not be written.
 */
import { computed, shallowRef } from 'vue'
import { getMonotonicNow } from '@numen/ui'
import type { BufferEditor, BufferState, OpenBuffer } from '@numen/plugin-host'
import type { PathRename } from '@/shared/lib/paths'
import {
  applyTabEvent,
  getState,
  isUnsavedTab,
  openTab,
  takeText,
  type Effect,
  type Event,
  type Tab,
  type Transition,
} from './tab'
import { createBufferQueue } from './queue'

/** How long after an editor refused a new text the file is read again. */
const REPLACE_RETRY_MS = 100

/** The file to open. `onClosed` is called once, when the file is closed or discarded. */
export interface OpenBufferOptions {
  readonly path: string
  readonly editor: BufferEditor
  readonly onClosed: () => void
}

function createCloseWaiters() {
  let waiting: ((isClosed: boolean) => void)[] = []

  return {
    isWaiting: (): boolean => waiting.length > 0,
    add: (answer: (isClosed: boolean) => void): void => {
      waiting.push(answer)
    },
    answer: (isClosed: boolean): void => {
      const answered = waiting
      waiting = []
      for (const one of answered) one(isClosed)
    },
  }
}

const hasEffect = (next: Transition, kind: Effect['kind']): boolean =>
  next.effects.some((effect) => effect.kind === kind)

const readBufferState = (tab: Tab, editor: BufferEditor): BufferState => ({
  path: tab.path,
  status: getState(tab),
  error: tab.error,
  hasUnsavedText: isUnsavedTab(tab) && isUnsavedTab(takeText(tab, editor.getText)),
})

type Queue = ReturnType<typeof createBufferQueue>

function executeEffect(
  { editor, queue, discard }: { editor: BufferEditor; queue: Queue; discard: () => void },
  dispatch: (event: Event) => void,
  effect: Effect,
): void {
  switch (effect.kind) {
    case 'read': {
      const { path, generation } = effect
      const answer = { kind: 'error', error: 'unreachable' } as const
      queue.read(path, generation).catch(() => dispatch({ kind: 'read', generation, answer }))
      return
    }
    case 'write':
      queue.write(effect).catch(() => dispatch({ kind: 'written', answer: { kind: 'unanswered' } }))
      return
    case 'startTimer':
      queue.startTimer(effect.after)
      return
    case 'cancelTimer':
      queue.cancelTimer()
      return
    case 'replace':
      editor.replaceText(effect.body)
      return
    case 'close':
      discard()
      return
    case 'keepOpen':
      // The transition answers the close that is waiting.
      return
  }
}

function createReread(dispatch: (event: Event) => void, getPath: () => string) {
  let timer: ReturnType<typeof setTimeout> | undefined
  const cancel = (): void => clearTimeout(timer)

  return {
    cancel,
    start: (): void => {
      cancel()
      timer = setTimeout(
        () => dispatch({ kind: 'changed', paths: [getPath()], renamed: [] }),
        REPLACE_RETRY_MS,
      )
    },
  }
}

function createTabRunner({ path, editor, onClosed }: OpenBufferOptions) {
  const opened = openTab(path)
  const tab = shallowRef<Tab>(opened.tab)
  const closeWaiters = createCloseWaiters()
  let isOpen = true

  const reread = createReread(
    (event) => dispatch(event),
    () => tab.value.path,
  )
  const queue = createBufferQueue({
    editor,
    isOpen: () => isOpen,
    dispatch: (event) => dispatch(event),
    resumeClosing: () => {
      if (closeWaiters.isWaiting()) dispatch({ kind: 'resumeClose' })
    },
  })

  const discard = (): void => {
    if (!isOpen) return
    isOpen = false
    reread.cancel()
    queue.discard()
    onClosed()
    closeWaiters.answer(true)
  }

  const applyTransition = (next: Transition): void => {
    tab.value = next.tab
    for (const effect of next.effects) executeEffect({ editor, queue, discard }, dispatch, effect)
    if (next.tab.pendingWrite !== null) return
    if (hasEffect(next, 'keepOpen')) closeWaiters.answer(false)
    queue.resolveFlush()
  }

  const isReplaceRefused = (current: Tab, next: Transition): boolean =>
    getState(current) !== 'loading' && hasEffect(next, 'replace') && !editor.canReplaceText()

  function dispatch(event: Event): void {
    if (!isOpen) return
    const current = event.kind === 'edited' ? tab.value : takeText(tab.value, editor.getText)
    const next = applyTabEvent(current, event)
    if (event.kind === 'read' && isReplaceRefused(current, next)) reread.start()
    else applyTransition(next)
  }

  applyTransition(opened)

  return { tab, dispatch, discard, closeWaiters, isOpen: () => isOpen, flush: queue.flushPending }
}

export function createOpenBuffer(options: OpenBufferOptions) {
  const { tab, dispatch, discard, closeWaiters, isOpen, flush } = createTabRunner(options)

  const close = (): Promise<boolean> =>
    new Promise((isDone) => {
      if (!isOpen()) return isDone(true)
      // A close already under way answers this one too.
      const isUnderWay = closeWaiters.isWaiting()
      closeWaiters.add(isDone)
      if (!isUnderWay) dispatch({ kind: 'close' })
    })

  const buffer: OpenBuffer = {
    state: computed(() => readBufferState(tab.value, options.editor)),
    recordEdit: () => dispatch({ kind: 'edited', at: getMonotonicNow() }),
    save: () => dispatch({ kind: 'save' }),
    flush,
    keep: () => dispatch({ kind: 'keepLocal' }),
    take: () => dispatch({ kind: 'takeFile' }),
    close,
    discard,
  }

  return {
    buffer,
    applyPathChanges: (paths: readonly string[], renamed: readonly PathRename[]): void =>
      dispatch({ kind: 'changed', paths, renamed }),
  }
}
