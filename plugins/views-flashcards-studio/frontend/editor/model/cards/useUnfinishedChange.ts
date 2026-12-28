/**
 * Whether the person is in the middle of a change that a new version of the file would break: a word an
 * input method composes, an item being dragged, a name that is not entered yet.
 */
import { onBeforeUnmount } from 'vue'

type UnfinishedChange = 'composition' | 'drag' | 'name'

/** The listeners of the element the editor is drawn in. */
export function useUnfinishedChange(setChanging: (isChanging: boolean) => void) {
  const unfinished = new Set<UnfinishedChange>()

  const begin = (change: UnfinishedChange): void => {
    unfinished.add(change)
    setChanging(true)
  }

  const finish = (...changes: readonly UnfinishedChange[]): void => {
    for (const change of changes) unfinished.delete(change)
    setChanging(unfinished.size > 0)
  }

  onBeforeUnmount(() => setChanging(false))

  return {
    compositionstart: () => begin('composition'),
    compositionend: () => finish('composition'),
    dragstart: () => begin('drag'),
    dragend: () => finish('drag'),
    // An item dropped into another list is drawn anew there, and its old element ends no drag.
    dropCapture: () => finish('drag'),
    input: ({ target }: Event) => {
      if ((target as Element).tagName === 'INPUT') begin('name')
    },
    focusout: () => finish('name', 'composition'),
    keydown: ({ key }: KeyboardEvent) => {
      if (key === 'Enter' || key === 'Escape') finish('name')
    },
  }
}
