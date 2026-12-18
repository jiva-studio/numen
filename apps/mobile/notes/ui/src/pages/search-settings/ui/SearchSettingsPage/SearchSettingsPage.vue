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
const { search, isLoading, isSwitching, recipes, deleting, problem, setOn, remove } =
  useSearchSettings(props.api, props.timer)
</script>

<template>
  <div class="search-settings" data-testid="search-settings">
    <h1 class="search-settings__title">{{ WORDS.title }}</h1>
    <div class="search-settings__block search-settings__switch">
      <div>
        <label for="semantic-search-switch" class="search-settings__name">
          {{ WORDS.semanticSearch }}
        </label>
        <p class="search-settings__description">{{ WORDS.computeDescription }}</p>
      </div>
      <Switch
        id="semantic-search-switch"
        :model-value="search?.isOn ?? false"
        :is-disabled="!search"
        :is-busy="isLoading || isSwitching"
        data-testid="semantic-search"
        @update:model-value="setOn"
      />
    </div>
    <p v-if="!isLoading && !search && !problem" class="search-settings__block" role="status">
      {{ WORDS.unavailable }}
    </p>
    <p
      v-if="search?.isOn && !recipes.some((recipe) => recipe.isCurrent && recipe.size > 0)"
      class="search-settings__block"
      role="status"
    >
      {{ WORDS.waitingForVectors }}
    </p>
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

.search-settings__description {
  margin: 0.25rem 0 0;
}

.search-settings__problem {
  color: var(--numen-alarm);
  line-height: var(--numen-line-height-relaxed);
}
</style>
