/**
 * The problems the settings show, with the ones the person dismissed left out until their words change, and whether one
 * of them asks for the backup of the identity.
 */
import { computed, ref, type Ref } from 'vue'
import type { Problem } from '@/features/problems'

const getMark = (problem: Problem): string => `${problem.title}\n${problem.detail}`

export function useProblemStack(problems: Readonly<Ref<readonly Problem[]>>) {
  const dismissed = ref<Readonly<Partial<Record<string, string>>>>({})
  const find = (id: string): Problem | undefined => problems.value.find((one) => one.id === id)
  const shown = computed(() => problems.value.filter((one) => dismissed.value[one.id] !== getMark(one)))
  return {
    shown,
    isBackupAsked: computed(() => shown.value.some((one) => one.page === 'words')),
    find,
    dismiss: (id: string): void => {
      const problem = find(id)
      if (problem) dismissed.value = { ...dismissed.value, [id]: getMark(problem) }
    },
  }
}
