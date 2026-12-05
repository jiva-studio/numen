import { ref } from 'vue'

/** What the entry of a list setting reads from the setting and where an added item goes. */
export interface ListEntrySource {
  readonly getItems: () => readonly string[]
  readonly onAdd: (item: string) => void
}

/**
 * The row a person types a new item of a list into. It is open from `start` until the item is
 * committed or discarded. Blank text and an item already listed add nothing, and a committed or
 * discarded row empties the text and closes.
 */
export function useListEntry(source: ListEntrySource) {
  const isAdding = ref(false)
  const text = ref('')

  function close(): void {
    isAdding.value = false
    text.value = ''
  }

  return {
    isAdding,
    text,
    start: (): void => {
      isAdding.value = true
    },
    input: (value: string): void => {
      text.value = value
    },
    commit: (): void => {
      if (!isAdding.value) return
      const item = text.value.trim()
      close()
      if (item === '' || source.getItems().includes(item)) return
      source.onAdd(item)
    },
    discard: close,
  }
}
