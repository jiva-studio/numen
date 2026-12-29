import { ref, type ComputedRef } from 'vue'
import type { Result } from '@numen/result'
import type { SearchSource, SearchState, SemanticSearch } from '@/entities/semantic-search'
import type { createFailureReporter } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

interface Deps {
  readonly search: ComputedRef<SemanticSearch | undefined>
  readonly state: SearchState
  readonly switchSearch: (
    search: SemanticSearch,
    isOn: boolean,
  ) => Promise<Result<undefined, string>>
  readonly chooseSource: (
    search: SemanticSearch,
    source: SearchSource,
  ) => Promise<Result<undefined, string>>
  readonly reportFailed: ReturnType<typeof createFailureReporter>
  readonly reload: () => Promise<void>
}

/** The switch of semantic search and the choice of its source, one change at a time. */
export function useSearchSwitches({
  search,
  state,
  switchSearch,
  chooseSource,
  reportFailed,
  reload,
}: Deps) {
  const isSwitching = ref(false)

  async function change(
    write: (current: SemanticSearch) => Promise<Result<undefined, string>>,
    next: Partial<SemanticSearch>,
    title: string,
  ): Promise<void> {
    const current = search.value
    if (current === undefined || isSwitching.value) return
    isSwitching.value = true
    try {
      const written = await write(current)
      if (!written.ok) {
        reportFailed(title, written.error)
        return
      }
      state.search.set({ ...current, ...next })
      await reload()
    } finally {
      isSwitching.value = false
    }
  }

  const setOn = (isOn: boolean): Promise<void> =>
    change(
      (current) => switchSearch(current, isOn),
      { isOn },
      isOn ? t('semanticSearch.notTurnedOn') : t('semanticSearch.notTurnedOff'),
    )

  async function setSource(source: SearchSource): Promise<void> {
    if (search.value?.source === source) return
    await change(
      (current) => chooseSource(current, source),
      { source },
      t('semanticSearch.sourceNotChanged'),
    )
  }

  return { isSwitching, switches: { setOn, setSource } }
}
