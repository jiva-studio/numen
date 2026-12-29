import { computed, watch } from 'vue'
import { getSentence, type ActionFailure } from '../lib/actionFailure'

/** Reports each problem of `getProblems` to `onFailure` when it appears. An empty text is no problem. */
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
