/**
 * The cloud data of the identity on the Account page: whether Delete cloud data is offered, which is while the person
 * chose the account server on this phone and this phone did not delete the cloud data, as on the desktop; the
 * deletion, after which the page says the cloud data is deleted; and the role of the identity in its subscription,
 * which the question before the deletion names. One deletion runs at a time; a failure is `problem`.
 */
import { computed, ref, type Ref } from 'vue'
import type { CloudDataApi } from '@/entities/cloud-data'
import type { AccountChoice } from '@/entities/subscription'

export function useCloudData(api: CloudDataApi, choice: Readonly<Ref<AccountChoice | null>>) {
  const isDeleted = ref(false)
  const problem = ref('')
  const isBusy = ref(false)

  const canDelete = computed(() => choice.value?.isChosen === true && !isDeleted.value)
  const role = computed(() => choice.value?.role ?? '')

  async function load(): Promise<void> {
    const read = await api.isDeleted()
    isDeleted.value = read.ok && read.value
  }

  async function remove(): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      const done = await api.delete()
      if (done.ok) isDeleted.value = true
      else problem.value = done.error
    } finally {
      isBusy.value = false
    }
  }

  return {
    canDelete,
    isDeleted,
    role,
    problem,
    load,
    remove,
    clear: (): void => {
      isDeleted.value = false
      problem.value = ''
    },
  }
}

export type CloudDataState = ReturnType<typeof useCloudData>
