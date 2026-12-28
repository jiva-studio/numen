import { ref, watch, type Ref } from 'vue'

/**
 * What a message field holds and what moves it to the end of its text. `getShownHeight` returns the height of the
 * lines of a dictation that have begun to appear, or nothing when all have.
 */
interface FieldScrollSources {
  readonly text: Ref<string>
  readonly isWide: Ref<boolean>
  readonly isOpen: () => boolean
  readonly getRecognition: () => { readonly draft: string } | undefined
  readonly getShownHeight?: () => number | undefined
}

function scrollToEnd(input: HTMLTextAreaElement, shownHeight: number | undefined): void {
  const { scrollHeight, clientHeight, scrollTop } = input
  if (shownHeight !== undefined) {
    const room = parseFloat(getComputedStyle(input).paddingBlockEnd) || 0
    input.scrollTop = Math.max(0, shownHeight + room - clientHeight)
  } else if (scrollTop < scrollHeight - clientHeight) input.scrollTop = scrollHeight
}

/**
 * Scrolls a message field to the end of its text once it is drawn, when it opens, and after each text a dictation
 * writes, again when that text changes the width of the field or more of its lines appear. Typing leaves the scroll
 * to the browser. Returns whether the text is longer than the field.
 */
export function useFieldScroll(
  field: Readonly<Ref<HTMLTextAreaElement | null>>,
  { text, isWide, isOpen, getRecognition, getShownHeight = () => undefined }: FieldScrollSources,
) {
  const isLong = ref(false)

  watch(
    [text, getShownHeight],
    () => {
      const { scrollHeight = 0, clientHeight = 0 } = field.value ?? {}
      isLong.value = scrollHeight > clientHeight + 1
    },
    { flush: 'post' },
  )

  watch(
    [field, isOpen, getRecognition, getShownHeight, isWide],
    ([input, open, recognition, shownHeight], [previousInput, wasOpen]) => {
      if (!input) return
      const isShown = input !== previousInput || (open && !wasOpen)
      if (isShown || recognition?.draft === text.value) scrollToEnd(input, shownHeight)
    },
    { flush: 'post' },
  )

  return isLong
}
