import { describe, expect, it } from 'vitest'
import { getBarPlaces, getMarkerOffset, getSearchRest } from './layout'

describe('where the parts of the bar stand', () => {
  it('shows the capsule, the search and the agent button at rest', () => {
    expect(getBarPlaces({ isSearching: false, isComposing: false, hasPage: false })).toEqual({
      capsule: 'shown',
      search: 'shown',
      agent: 'shown',
      page: 'sunk',
    })
  })

  it('moves the capsule and the agent button aside for a search', () => {
    expect(getBarPlaces({ isSearching: true, isComposing: false, hasPage: false })).toMatchObject({
      capsule: 'aside',
      search: 'shown',
      agent: 'aside',
      page: 'sunk',
    })
  })

  it('moves the capsule and the search aside for a message', () => {
    expect(getBarPlaces({ isSearching: false, isComposing: true, hasPage: false })).toMatchObject({
      capsule: 'aside',
      search: 'aside',
      agent: 'shown',
      page: 'sunk',
    })
  })

  it('sinks the capsule and the search and raises the page buttons under a page', () => {
    expect(getBarPlaces({ isSearching: false, isComposing: false, hasPage: true })).toEqual({
      capsule: 'sunk',
      search: 'sunk',
      agent: 'shown',
      page: 'shown',
    })
  })

  it('moves the page buttons aside for a message under a page', () => {
    expect(getBarPlaces({ isSearching: false, isComposing: true, hasPage: true })).toEqual({
      capsule: 'sunk',
      search: 'sunk',
      agent: 'shown',
      page: 'aside',
    })
  })
})

describe('the lengths of the capsule', () => {
  it('rests the search after the avatar and every view', () => {
    expect(getSearchRest(3)).toBe('calc(4 * 3rem + 3 * 0.25rem + 1rem)')
  })

  it('puts the marker under the view at an index, past the avatar', () => {
    expect(getMarkerOffset(0)).toBe('calc(3.5rem + 0 * 3.25rem)')
    expect(getMarkerOffset(2)).toBe('calc(3.5rem + 2 * 3.25rem)')
  })
})
