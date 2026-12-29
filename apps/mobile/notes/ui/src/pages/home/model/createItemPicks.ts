import type { useSearch } from './useSearch'
import type { useVaultItems } from './useVaultItems'

/** Opens a file or moves the plex to it, and closes the search the file was picked in. */
export function createItemPicks(
  items: Pick<ReturnType<typeof useVaultItems>, 'open' | 'focus'>,
  search: Pick<ReturnType<typeof useSearch>, 'isSearching'>,
) {
  return {
    openItem: (path: string): void => {
      search.isSearching.value = false
      items.open(path)
    },
    focusItem: (path: string): void => {
      search.isSearching.value = false
      items.focus(path)
    },
  }
}
