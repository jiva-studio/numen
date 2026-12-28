import { ref, shallowRef, watch, type Ref } from 'vue'
import { getMonotonicNow } from '@numen/ui'
import { getPreviewParts, type PreviewPart } from '../lib/preview'
import { createTypedWords, getLastAnimation, updateWords, type TypedWord } from '../lib/typing'

/** What is drawn over the field, and the id of the letter or the word whose animation ends last. */
interface DraftPreview {
  readonly parts: readonly PreviewPart[]
  readonly lastId: number
}

interface Recognition {
  readonly draft: string
  readonly start: number
}

/** Shows the words of a dictation letter by letter, while the field already holds the whole text. */
export function useDictationPreview(
  text: Ref<string>,
  getRecognition: () => Recognition | undefined,
  field: Readonly<Ref<HTMLTextAreaElement | null>>,
  getNow: () => number = getMonotonicNow,
) {
  const preview = shallowRef<DraftPreview | null>(null)
  const scrollTop = ref(0)
  let words: readonly TypedWord[] = []
  let lastId = 0
  const createId = () => ++lastId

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
    const { start } = recognition
    const now = getNow()
    const drawn = preview.value ? words : createTypedWords(previous.slice(start), createId)
    words = updateWords(drawn, draft.slice(start), { now, createId })
    const last = getLastAnimation(words, now)
    preview.value = last
      ? { parts: getPreviewParts(draft.slice(0, start), words), lastId: last.id }
      : null
  })
  watch(preview, onScroll, { flush: 'post' })

  return { preview, scrollTop, clear, onScroll }
}
