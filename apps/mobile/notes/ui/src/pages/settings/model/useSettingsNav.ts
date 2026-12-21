/** The pages of the settings, one over another: the page in front is the last; Back leaves it. */
import { computed, ref } from 'vue'

export function useSettingsNav(start: readonly string[]) {
  const stack = ref<string[]>([...start])
  return {
    depth: computed(() => stack.value.length),
    page: computed(() => stack.value.at(-1) ?? 'root'),
    open: (next: string): void => {
      stack.value.push(next)
    },
    /** Puts `next` in place of the page in front, so Back leads past it. */
    replace: (next: string): void => {
      stack.value.splice(-1, 1, next)
    },
    back: (): void => {
      stack.value.pop()
    },
  }
}

export type SettingsNav = ReturnType<typeof useSettingsNav>
