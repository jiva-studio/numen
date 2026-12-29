import { computed, watch } from 'vue'
import { getSentence, type ActionFailure } from '../lib/actionFailure'

/** Reports to `onFailure` each of the problems `getProblems` gives, once until it goes away. An empty one is none. */
export function useProblemNotices(
  getProblems: () => readonly string[],
  onFailure: (failure: ActionFailure) => void,
): void {
  const problems = computed(() => [...new Set(getProblems().filter((one) => one.trim() !== ''))])
  watch(
    problems,
    (shown, before = []) => {
      for (const problem of shown) {
        if (!before.includes(problem)) onFailure({ title: getSentence(problem), reason: '' })
      }
    },
    { immediate: true },
  )
}
