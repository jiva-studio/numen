import { ref, shallowRef, watch, type Ref } from 'vue'

interface DraftPreview {
  readonly id: number
  readonly before: string
  readonly parts: readonly string[]
  readonly lastWord: number
}

interface Recognition {
  readonly draft: string
  readonly start: number
}

function getChangedWordStart(previous: string, draft: string, start: number): number {
  let offset = start
  // Stryker disable next-line ConditionalExpression,EqualityOperator: past the end of the previous text the two characters match only when the texts are equal, which returns before this
  while (offset < previous.length && previous[offset] === draft[offset]) offset++
  while (offset > start && !/\s/u.test(draft.slice(offset - 1, offset + 1))) offset--
  return offset
}

/** Shows new recognition words while their opacity rises. */
export function useDictationPreview(
  text: Ref<string>,
  getRecognition: () => Recognition | undefined,
  field: Readonly<Ref<HTMLTextAreaElement | null>>,
) {
  const preview = shallowRef<DraftPreview | null>(null)
  const scrollTop = ref(0)
  let id = 0

  function clear(): void {
    preview.value = null
  }

  function onScroll(): void {
    scrollTop.value = field.value?.scrollTop ?? 0
  }

  watch([text, getRecognition], ([draft, recognition], [previous]) => {
    if (draft === previous) return
    if (!recognition || recognition.draft !== draft) {
      clear()
      return
    }
    const start = getChangedWordStart(previous, draft, recognition.start)
    const parts = draft.slice(start).match(/\s+|\S+/gu) ?? []
    // Stryker disable next-line ArithmeticOperator: an index past the end reads nothing, which the loop below skips as a blank
    let lastWord = parts.length - 1
    // Stryker disable next-line OptionalChaining: lastWord stays inside parts while it is 0 or more, so the read never meets nothing
    while (lastWord >= 0 && !parts[lastWord]?.trim()) lastWord--
    if (lastWord < 0) {
      clear()
      return
    }
    // Stryker disable next-line UpdateOperator: the id only has to differ from the one before, so counting down works as counting up
    preview.value = { id: ++id, before: draft.slice(0, start), parts, lastWord }
  })
  watch(preview, onScroll, { flush: 'post' })

  return { preview, scrollTop, clear, onScroll }
}
