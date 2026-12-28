<script setup lang="ts">
/**
 * The recipes the index keeps vectors of, one row each: the name of the search source, the width of its vectors and
 * the space they take. The recipe search uses now is first and says so; a tap on any other row opens a sheet that
 * deletes its vectors, emitted as `delete`. `deleting` is the recipe being deleted, empty while none is.
 */
import { computed, ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { getRecipeRows } from '../../lib/getRecipeRows'
import type { VectorRecipeRow } from '../../lib/searchSettings'
import type { VectorRecipe } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ recipes: readonly VectorRecipe[]; deleting: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ delete: [recipe: string] }>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => getRecipeRows(props.recipes))
const asked = ref<VectorRecipeRow | null>(null)
</script>

<template>
  <SettingsGroup v-if="rows.length > 0" :title="t('semanticSearch.vectors')">
    <ValueRow
      v-for="row in rows"
      :key="row.recipe"
      :title="row.name"
      :detail="row.detail"
      :value="row.isCurrent ? t('semanticSearch.current') : props.deleting === row.recipe ? t('semanticSearch.deleting') : ''"
      :is-static="row.isCurrent || props.deleting !== ''"
      data-testid="vector-recipe"
      @open="asked = row"
    />
  </SettingsGroup>
  <ActionSheet
    v-if="asked"
    open
    :title="asked.name"
    :detail="asked.detail"
    :items="[]"
    :cancel-label="t('semanticSearch.cancel')"
    :done-label="t('semanticSearch.delete')"
    done-tone="alarm"
    @update:open="asked = null"
    @done="emit('delete', asked.recipe)"
  />
</template>
