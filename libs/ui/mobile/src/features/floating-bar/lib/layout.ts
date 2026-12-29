/**
 * Where the parts of the floating bar stand, in lengths of CSS. The capsule
 * holds the avatar and one button per view, each 3rem wide, 0.25rem apart,
 * inside 0.25rem of padding; the search button rests 0.5rem after it.
 */

/** Where the search button rests after a capsule of `count` views. */
export function getSearchRest(count: number): string {
  return `calc(${count + 1} * 3rem + ${count} * 0.25rem + 1rem)`
}

/** The offset of the capsule marker from its start, for the view at `index` (the first is 0). */
export function getMarkerOffset(index: number): string {
  return `calc(3.5rem + ${index} * 3.25rem)`
}

/** Where a part of the bar is: in place, moved aside for another part, or sunk below the edge. */
type BarPlace = 'shown' | 'aside' | 'sunk'

/** What the bar is doing: searching, writing a message, or showing a page over its views. */
export interface BarMode {
  readonly isSearching: boolean
  readonly isComposing: boolean
  readonly hasPage: boolean
}

/** The place of each part of the bar in a mode. */
export interface BarPlaces {
  readonly capsule: BarPlace
  readonly search: BarPlace
  readonly agent: BarPlace
  readonly page: BarPlace
}

/**
 * The places of the parts in a mode. A page over the views sinks the capsule
 * and the search and raises the page's own buttons, which a message moves
 * aside; a search moves the capsule and the agent button aside; a message
 * moves the capsule and the search aside.
 */
export function getBarPlaces(mode: BarMode): BarPlaces {
  if (mode.hasPage) {
    const page = mode.isComposing ? 'aside' : 'shown'
    return { capsule: 'sunk', search: 'sunk', agent: 'shown', page }
  }
  if (mode.isSearching) return { capsule: 'aside', search: 'shown', agent: 'aside', page: 'sunk' }
  if (mode.isComposing) return { capsule: 'aside', search: 'aside', agent: 'shown', page: 'sunk' }
  return { capsule: 'shown', search: 'shown', agent: 'shown', page: 'sunk' }
}
