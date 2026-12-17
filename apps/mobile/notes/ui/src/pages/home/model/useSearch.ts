import { ref, watch } from 'vue'

/** The search over the bar: whether it is open, and its query, which is cleared when it closes. */
export function useSearch() {
  const query = ref('')
  const isSearching = ref(false)
  watch(isSearching, (open) => {
    if (!open) query.value = ''
  })
  return { query, isSearching }
}
