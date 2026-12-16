/**
 * A key for the pane of a tab that changes when the tab is opened again under its id, so the
 * pane is drawn anew for the new state rather than kept with the state it was set up with.
 */
const keys = new WeakMap<object, number>()
let lastKey = 0

export function getTabStateKey(state: object): number {
  const known = keys.get(state)
  if (known !== undefined) return known
  lastKey += 1
  keys.set(state, lastKey)
  return lastKey
}
