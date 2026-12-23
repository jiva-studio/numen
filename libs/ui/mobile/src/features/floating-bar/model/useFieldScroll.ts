import { ref, watch, type Ref } from 'vue'

/** What a message field holds and what moves it to the end of its text. */
interface FieldScrollSources {
  readonly text: Ref<string>
  readonly isWide: Ref<boolean>
  readonly isOpen: () => boolean
  readonly getRecognition: () => { readonly draft: string } | undefined
}

function scrollToEnd(input: HTMLTextAreaElement): void {
  const { scrollHeight, clientHeight, scrollTop } = input
  if (scrollTop < scrollHeight - clientHeight) input.scrollTop = scrollHeight
}

/**
 * Scrolls a message field to the end of its text once it is drawn, when it opens, and after each text a dictation
 * writes, again when that text changes the width of the field. Typing leaves the scroll to the browser. Returns
 * whether the text is longer than the field.
 */
export function useFieldScroll(
  field: Readonly<Ref<HTMLTextAreaElement | null>>,
  { text, isWide, isOpen, getRecognition }: FieldScrollSources,
) {
  const isLong = ref(false)

  watch(
    text,
    () => {
      const { scrollHeight = 0, clientHeight = 0 } = field.value ?? {}
      isLong.value = scrollHeight > clientHeight + 1
    },
    { flush: 'post' },
  )

  watch(
    [field, isOpen, getRecognition, isWide],
    ([input, open, recognition], [previousInput, wasOpen]) => {
      if (!input) return
      const isShown = input !== previousInput || (open && !wasOpen)
      if (isShown || recognition?.draft === text.value) scrollToEnd(input)
    },
    { flush: 'post' },
  )

  return isLong
}
