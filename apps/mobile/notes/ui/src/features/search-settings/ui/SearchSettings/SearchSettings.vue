<script setup lang="ts">
/**
 * The search settings of the phone: the switch "Semantic search" with how far indexing the notes and indexing them
 * by meaning are under it, and the recipes the index keeps vectors of with the deletion of the ones search does not use.
 * What `state` holds from the last opening is shown until it is read again.
 */
import { SettingsGroup, SwitchRow, type Timer } from '@numen/mobile-ui'
import {
  createSearchState,
  type SearchSettingsApi,
  type SearchState,
} from '@/entities/semantic-search'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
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
const { search, isBusy, recipes, deleting, problem, statusLines, setOn, remove } =
  useSearchSettings(props.api, props.timer, props.state, (failure) => emit('failure', failure))
</script>

<template>
  <section class="search-settings" :aria-label="t('semanticSearch.title')" data-testid="search-settings">
    <SettingsGroup>
      <SwitchRow
        :model-value="search?.isOn ?? false"
        :title="t('semanticSearch.title')"
        :detail="statusLines[0] ?? t('semanticSearch.description')"
        :is-disabled="!search"
        :is-busy="isBusy"
        data-testid="semantic-search"
        @update:model-value="setOn"
      />
    </SettingsGroup>
    <p v-for="line in statusLines.slice(1)" :key="line" class="search-settings__note" role="status">
      {{ line }}
    </p>
    <VectorRecipeList :recipes="recipes" :deleting="deleting" @delete="remove" />
    <p v-if="problem" class="search-settings__note search-settings__problem" role="alert">
      {{ problem }}
    </p>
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

.search-settings__problem {
  color: var(--numen-alarm);
}
</style>
