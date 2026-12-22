import { nextTick, ref, watch, type Ref } from 'vue'

/** The part of the widest one-line text a text must be shorter than to go back between the buttons. */
const NARROW_AGAIN = 0.5

/**
 * Whether the text of a message field takes the whole width, with the buttons in a row under it. It does once it no
 * longer fits on one line between them, and goes back only when it is much shorter, so it does not jump at the edge.
 */
export function useWideField(text: Ref<string>, isOpen: Ref<boolean>, hasLines: () => boolean) {
  const isWide = ref(false)
  let widenedAt = 0

  const update = (): void => {
    const { length } = text.value.trim()
    if (isWide.value) {
      isWide.value = length >= widenedAt * NARROW_AGAIN && length > 0
    } else if (hasLines()) {
      isWide.value = true
      widenedAt = length
    }
  }

  watch(
    [text, isOpen],
    async () => {
      await nextTick()
      update()
    },
    { flush: 'post', immediate: true },
  )
  return isWide
}
