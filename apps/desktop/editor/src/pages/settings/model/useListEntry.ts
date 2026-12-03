import { computed, ref } from 'vue'

/** What the entry of a list setting reads from the setting and where an added item goes. */
export interface ListEntrySource {
  readonly getItems: () => readonly string[]
  readonly onAdd: (item: string) => void
}

/**
 * The text typed to add an item to a list. Blank text adds nothing, an item already listed is refused and
 * remembered in `listedTwice` until the text changes, and an added item empties the input.
 */
export function useListEntry(source: ListEntrySource) {
  const text = ref('')
  const listedTwice = ref('')
  const item = computed(() => text.value.trim())

  return {
    text,
    listedTwice,
    item,
    input: (value: string): void => {
      text.value = value
      listedTwice.value = ''
    },
    add: (): void => {
      if (item.value === '') return
      if (source.getItems().includes(item.value)) {
        listedTwice.value = item.value
        return
      }
      source.onAdd(item.value)
      text.value = ''
    },
    clear: (): void => {
      text.value = ''
      listedTwice.value = ''
    },
  }
}
