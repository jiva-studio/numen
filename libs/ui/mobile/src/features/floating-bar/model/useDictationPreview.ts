import { ref, shallowRef, watch, type Ref } from 'vue'

interface DraftPreview {
  readonly before: string
  readonly appended: string
}

/** Shows forward growth of the interim transcript for the duration of its fade. */
export function useDictationPreview(
  text: Ref<string>,
  getInterimLength: () => number,
  field: Readonly<Ref<HTMLTextAreaElement | null>>,
) {
  const preview = shallowRef<DraftPreview | null>(null)
  const scrollTop = ref(0)

  function clear(): void {
    preview.value = null
  }

  function onScroll(): void {
    scrollTop.value = field.value?.scrollTop ?? 0
  }

  watch([text, getInterimLength], ([draft, interimLength], [previous]) => {
    if (interimLength === 0 || !draft.startsWith(previous)) {
      clear()
      return
    }
    if (draft === previous) return
    const start = Math.max(previous.length, draft.length - interimLength)
    const appended = draft.slice(start)
    if (!appended.trim() || (start > 0 && !/\s/u.test(draft.slice(start - 1, start + 1)))) {
      clear()
      return
    }
    preview.value = { before: draft.slice(0, start), appended }
  })
  watch(preview, onScroll, { flush: 'post' })

  return { preview, scrollTop, clear, onScroll }
}
