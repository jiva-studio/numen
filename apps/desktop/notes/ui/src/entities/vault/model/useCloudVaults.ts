/** The cloud vaults of the window; a refresh during a running one runs once after it. */
import { computed, shallowRef } from 'vue'
import type { RemoteVaults } from '../api/remoteVaults'
import { selectNewCloudVaults, type CloudVault } from '../lib/cloudVault'

export function useCloudVaults(
  remote: Pick<RemoteVaults, 'list'>,
  readScope?: () => Promise<string | undefined>,
) {
  const known = shallowRef<readonly CloudVault[]>([])
  const problem = shallowRef('')
  let isRefreshing = false
  let isAskedAgain = false
  let generation = 0
  let scope: string | undefined

  const invalidate = () => {
    generation++
    scope = undefined
    known.value = []
    problem.value = ''
  }

  const updateList = (listed: Awaited<ReturnType<RemoteVaults['list']>>) => {
    if (listed.ok) known.value = listed.value
    else if (listed.isRefused) known.value = []
    problem.value = !listed.ok && listed.isRefused ? listed.error : ''
  }

  const readList = async (): Promise<void> => {
    const request = generation
    const current = readScope ? await readScope() : ''
    if (request !== generation) return
    if (current !== scope) known.value = []
    scope = current
    if (current === undefined) return
    const listed = await remote.list()
    if (request !== generation) return
    if (readScope && current !== (await readScope())) {
      invalidate()
      return
    }
    if (request !== generation) return
    updateList(listed)
  }

  const takeAskedAgain = (): boolean => {
    const wasAsked = isAskedAgain
    isAskedAgain = false
    return wasAsked
  }

  const refresh = async (): Promise<void> => {
    if (isRefreshing) {
      isAskedAgain = true
      return
    }
    isRefreshing = true
    try {
      await readList()
      while (takeAskedAgain()) await readList()
    } finally {
      isRefreshing = false
    }
  }

  return {
    /** The cloud vaults that are not on this device, as last known. */
    fresh: computed(() => selectNewCloudVaults(known.value)),
    /** Every cloud vault, as last known. */
    all: known,
    /** Why the last list holds no vault: the reason the provider refused to list, empty when it did not refuse. */
    problem,
    refresh,
    invalidate,
  }
}

export type CloudVaults = ReturnType<typeof useCloudVaults>
