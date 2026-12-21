/** The problems the settings show, with the ones the person dismissed left out while they stay the same. */
import { computed, ref, type Ref } from 'vue'
import { getProblemMark, getShownProblems } from '../lib/problems'
import type { SettingsProblem } from '../lib/settings'

export function useProblems(problems: Ref<readonly SettingsProblem[]>) {
  const dismissed = ref<Record<string, string>>({})
  return {
    shown: computed(() => getShownProblems(problems.value, dismissed.value)),
    find: (id: string): SettingsProblem | undefined => problems.value.find((one) => one.id === id),
    dismiss: (id: string): void => {
      const problem = problems.value.find((one) => one.id === id)
      if (problem) dismissed.value = { ...dismissed.value, [id]: getProblemMark(problem) }
    },
  }
}
