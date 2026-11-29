/** The columns of the scroll layout: windows stacked in columns, each with a share of the height. */

export interface Win {
  readonly id: string
  readonly weight: number
}

export interface Column {
  readonly id: string
  readonly width: number
  readonly wins: readonly Win[]
}

export const MIN_WIDTH = 240
export const DEFAULT_WIDTH = 560
export const MIN_WEIGHT = 0.15

let counter = 0
export const makeColumnId = (): string => `column-${++counter}`

const withoutWin = (columns: readonly Column[], id: string): Column[] =>
  columns
    .map((one) => ({ ...one, wins: one.wins.filter((win) => win.id !== id) }))
    .filter((one) => one.wins.length > 0)

/** Follows the tabs of the window: a gone tab leaves, a new one gets a column right of the front one. */
export function reconcile(
  columns: readonly Column[],
  ids: readonly string[],
  front: string | undefined,
): Column[] {
  const known = new Set(columns.flatMap((one) => one.wins.map((win) => win.id)))
  let result: Column[] = columns
    .map((one) => ({ ...one, wins: one.wins.filter((win) => ids.includes(win.id)) }))
    .filter((one) => one.wins.length > 0)
  for (const id of ids.filter((one) => !known.has(one))) {
    const found = result.findIndex((one) => one.wins.some((win) => win.id === front))
    const at = found < 0 ? result.length - 1 : found
    const made: Column = {
      id: makeColumnId(),
      width: DEFAULT_WIDTH,
      wins: [{ id, weight: 1 }],
    }
    result = [...result.slice(0, at + 1), made, ...result.slice(at + 1)]
  }
  return result
}

export type Placement = 'before' | 'after'

/** Puts a window above or under another one, in the column of that one. */
export function stackAt(
  columns: readonly Column[],
  id: string,
  target: string,
  placement: Placement,
): Column[] {
  if (id === target) return [...columns]
  return withoutWin(columns, id).map((one) => {
    const at = one.wins.findIndex((win) => win.id === target)
    if (at < 0) return one
    const insert = placement === 'before' ? at : at + 1
    const wins = [...one.wins.slice(0, insert), { id, weight: 1 }, ...one.wins.slice(insert)]
    return { ...one, wins }
  })
}

/** Puts a window in a column of its own at a place between the columns. */
export function putInNewColumn(columns: readonly Column[], id: string, index: number): Column[] {
  const before = columns.slice(0, index).map((one) => one.id)
  const rest = withoutWin(columns, id)
  const made: Column = { id: makeColumnId(), width: DEFAULT_WIDTH, wins: [{ id, weight: 1 }] }
  const at = rest.filter((one) => before.includes(one.id)).length
  return [...rest.slice(0, at), made, ...rest.slice(at)]
}

export function resizeColumn(columns: readonly Column[], id: string, width: number): Column[] {
  return columns.map((one) =>
    one.id === id ? { ...one, width: Math.max(MIN_WIDTH, width) } : one,
  )
}

/** Moves the border under the window at `index` of a column: `delta` is the share it takes from the next window. */
export function resizeWin(
  columns: readonly Column[],
  columnId: string,
  index: number,
  delta: number,
): Column[] {
  return columns.map((one) => {
    if (one.id !== columnId) return one
    const above = one.wins[index]
    const below = one.wins[index + 1]
    if (!above || !below) return one
    const total = above.weight + below.weight
    const next = Math.min(total - MIN_WEIGHT, Math.max(MIN_WEIGHT, above.weight + delta))
    return {
      ...one,
      wins: one.wins.map((win, at) =>
        at === index ? { ...win, weight: next } : at === index + 1 ? { ...win, weight: total - next } : win,
      ),
    }
  })
}
