import type { TabStore } from './tabStore'

/**
 * The key of the pane of a tab, which changes when the tab is opened again under its id, so the
 * pane is drawn anew for the new state rather than kept with the state it was set up with.
 */
export function createPaneKeys(store: Pick<TabStore, 'open'>) {
  const keys = new WeakMap<object, number>()
  let lastKey = 0
  return (id: string): string => {
    const state = store.open.value.get(id)?.state
    if (!state) return id
    let key = keys.get(state)
    if (key === undefined) {
      lastKey += 1
      key = lastKey
      keys.set(state, key)
    }
    return `${id}#${key}`
  }
}
