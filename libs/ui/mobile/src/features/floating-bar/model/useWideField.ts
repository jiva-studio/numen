import { nextTick, ref, watch, type Ref } from 'vue'

/** The part of the widest one-line text a text must be shorter than to go back between the buttons. */
const NARROW_AGAIN = 0.5

/**
 * Whether the text of a message field takes the whole width, with the buttons in a row under it. It does once it no
 * longer fits on one line between them, or once a dictation that takes the row has text over it. It stays wide while
 * the dictation takes the row, and goes back only when the text is much shorter, so it does not jump at the edge.
 */
export function useWideField(
  text: Ref<string>,
  isOpen: Ref<boolean>,
  hasLines: () => boolean,
  isRowTaken: () => boolean = () => false,
) {
  const isWide = ref(false)
  let widenedAt = 0

  const update = (): void => {
    const { length } = text.value.trim()
    if (isWide.value) {
      isWide.value = isRowTaken() || (length >= widenedAt * NARROW_AGAIN && length > 0)
    } else if (hasLines() || (isRowTaken() && length > 0)) {
      isWide.value = true
      widenedAt = length
    }
  }

  watch(
    [text, isOpen, isRowTaken],
    async () => {
      await nextTick()
      update()
    },
    { flush: 'post', immediate: true },
  )
  return isWide
}
