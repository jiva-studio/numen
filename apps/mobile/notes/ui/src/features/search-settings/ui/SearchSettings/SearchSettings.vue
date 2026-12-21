<script setup lang="ts">
/**
 * The search settings of the phone: the switch "Semantic search", how far indexing the notes and indexing them by
 * meaning are, and the recipes the index keeps vectors of with the deletion of the ones search does not use.
 */
import { SettingsGroup, SwitchRow, type Timer } from '@numen/mobile-ui'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import { useSearchSettings } from '../../model/useSearchSettings'
import { WORDS } from '../../words'
import VectorRecipeList from '../VectorRecipeList/VectorRecipeList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ api: SearchSettingsApi; timer: Timer }>()

/* --------------------------------- State ---------------------------------- */
const { search, isBusy, recipes, deleting, problem, statusLines, setOn, remove } =
  useSearchSettings(props.api, props.timer)
</script>

<template>
  <section class="search-settings" :aria-label="WORDS.semanticSearch" data-testid="search-settings">
    <SettingsGroup>
      <SwitchRow
        :model-value="search?.isOn ?? false"
        :title="WORDS.semanticSearch"
        :detail="WORDS.computeDescription"
        :is-disabled="!search"
        :is-busy="isBusy"
        data-testid="semantic-search"
        @update:model-value="setOn"
      />
    </SettingsGroup>
    <p v-for="line in statusLines" :key="line" class="search-settings__note" role="status">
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
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.search-settings__note {
  margin: -1rem var(--numen-sheet-row-pad) 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.search-settings__problem {
  color: var(--numen-alarm);
}
</style>
