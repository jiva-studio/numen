<script setup lang="ts">
/**
 * The search settings of the phone: the switch "Semantic search" with how far indexing the notes and indexing them
 * by meaning are under it, the source of the vectors, and the recipes the index keeps vectors of with the deletion of the ones search does not use.
 * What `state` holds from the last opening is shown until it is read again.
 */
import { computed, ref } from 'vue'
import { ActionSheet, SettingsGroup, SwitchRow, ValueRow, type Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  createSearchState,
  type SearchSettingsApi,
  type SearchSource,
  type SearchState,
} from '@/entities/semantic-search'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { useProblemNotices } from '@/shared/model/useProblemNotices'
import { useSearchSettings } from '../../model/useSearchSettings'
import VectorRecipeList from '../VectorRecipeList/VectorRecipeList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = withDefaults(
  defineProps<{ api: SearchSettingsApi; timer: Timer; state?: SearchState }>(),
  { state: createSearchState },
)

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ failure: [failure: ActionFailure] }>()

/* --------------------------------- State ---------------------------------- */
const { search, isBusy, recipes, deleting, problem, statusLines, switches, remove } =
  useSearchSettings(props.api, props.timer, props.state, (failure) => emit('failure', failure))
const isSourceOpen = ref(false)
const sources = computed(() => [
  { id: 'local', text: t('semanticSearch.localModel') },
  { id: 'connection', text: t('semanticSearch.connection') },
])

/* --------------------------------- Hooks ---------------------------------- */
useProblemNotices(
  () => [problem.value],
  (failure) => emit('failure', failure),
)

/* -------------------------------- Handlers -------------------------------- */
function onChooseSource(id: string): void {
  runInBackground(switches.setSource(id as SearchSource), reportFailure)
}
</script>

<template>
  <section
    class="search-settings"
    :aria-label="t('semanticSearch.title')"
    data-testid="search-settings"
  >
    <SettingsGroup>
      <SwitchRow
        :model-value="search?.isOn ?? false"
        :title="t('semanticSearch.title')"
        :detail="statusLines[0] ?? ''"
        :is-disabled="!search"
        :is-busy="isBusy"
        data-testid="semantic-search"
        @update:model-value="switches.setOn"
      />
      <ValueRow
        v-if="search"
        :title="t('semanticSearch.source')"
        :value="sources.find((one) => one.id === search?.source)?.text ?? ''"
        :is-busy="isBusy"
        data-testid="search-source"
        @open="isSourceOpen = !isBusy"
      />
    </SettingsGroup>
    <p v-for="line in statusLines.slice(1)" :key="line" class="search-settings__note" role="status">
      {{ line }}
    </p>
    <VectorRecipeList :recipes="recipes" :deleting="deleting" @delete="remove" />
    <ActionSheet
      v-model:open="isSourceOpen"
      :title="t('semanticSearch.source')"
      :items="sources"
      :current="search?.source"
      :cancel-label="t('common.cancel')"
      @act="onChooseSource"
    />
  </section>
</template>

<style scoped>
.search-settings {
  max-inline-size: 36rem;
  margin: 0 auto;
}

.search-settings__note {
  margin: -1rem var(--numen-sheet-row-pad) 1.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}
</style>
