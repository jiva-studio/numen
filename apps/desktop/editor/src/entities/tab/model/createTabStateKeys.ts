/**
 * Keys for the pane of a tab that change when the tab is opened again under its id, so the pane
 * is drawn anew for the new state rather than kept with the state it was set up with.
 */
export function createTabStateKeys() {
  const keys = new WeakMap<object, number>()
  let lastKey = 0
  return (state: object): number => {
    const known = keys.get(state)
    if (known !== undefined) return known
    lastKey += 1
    keys.set(state, lastKey)
    return lastKey
  }
}
