<script setup lang="ts">
/**
 * The search settings of the phone: the switch "Semantic search", and the recipes the index keeps vectors of with
 * the deletion of the ones search does not use.
 */
import { Switch } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import { useSearchSettings } from '../../model/useSearchSettings'
import { WORDS } from '../../words'
import VectorRecipeList from '../VectorRecipeList/VectorRecipeList.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ api: SearchSettingsApi; timer: Timer }>()

/* --------------------------------- State ---------------------------------- */
const { search, isSwitching, recipes, deleting, problem, setOn, remove } = useSearchSettings(
  props.api,
  props.timer,
)
</script>

<template>
  <div class="search-settings" data-testid="search-settings">
    <h1 class="search-settings__title">{{ WORDS.title }}</h1>
    <label v-if="search" class="search-settings__block search-settings__switch">
      <span class="search-settings__name">{{ WORDS.semanticSearch }}</span>
      <Switch
        :model-value="search.isOn"
        :is-busy="isSwitching"
        data-testid="semantic-search"
        @update:model-value="setOn"
      />
    </label>
    <VectorRecipeList
      class="search-settings__block"
      :recipes="recipes"
      :deleting="deleting"
      @delete="remove"
    />
    <p v-if="problem" class="search-settings__block search-settings__problem" role="alert">
      {{ problem }}
    </p>
  </div>
</template>

<style scoped>
.search-settings__title {
  margin: 0 0.25rem 1.5rem;
  font-size: var(--numen-phone-title);
  font-weight: var(--numen-weight-bold);
  letter-spacing: var(--numen-tracking-tighter);
}

.search-settings__block {
  max-inline-size: 36rem;
  margin: 0 auto 1.5rem;
}

.search-settings__switch {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  justify-content: space-between;
  padding: 1rem;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
}

.search-settings__name {
  font-weight: var(--numen-weight-semibold);
}

.search-settings__problem {
  color: var(--numen-alarm);
  line-height: var(--numen-line-height-relaxed);
}
</style>
