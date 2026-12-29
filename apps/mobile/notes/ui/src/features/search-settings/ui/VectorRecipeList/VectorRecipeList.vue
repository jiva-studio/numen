<script setup lang="ts">
/**
 * The recipes the index keeps vectors of, one row each: the name of the search source, the space its vectors take, and
 * their width. The recipe search uses now is first and has how far the vault is indexed; a tap on any other row opens a
 * sheet that deletes its vectors, emitted as `delete`. `deleting` is the recipe being deleted, empty while none is.
 */
import { computed, ref } from 'vue'
import { ActionSheet, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { getRecipeRows } from '../../lib/getRecipeRows'
import type { VectorRecipeRow } from '../../lib/searchSettings'
import type { IndexState, VectorRecipe } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  recipes: readonly VectorRecipe[]
  progress?: IndexState['progress']
  deleting: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ delete: [recipe: string] }>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => getRecipeRows(props.recipes, props.progress))
const asked = ref<VectorRecipeRow | null>(null)
</script>

<template>
  <SettingsGroup v-if="rows.length > 0" :title="t('semanticSearch.vectors')">
    <ValueRow
      v-for="row in rows"
      :key="row.recipe"
      :title="row.name"
      :detail="row.detail"
      :value="props.deleting === row.recipe ? t('semanticSearch.deleting') : row.size"
      :is-static="row.isCurrent || props.deleting !== ''"
      data-testid="vector-recipe"
      @open="asked = row"
    />
  </SettingsGroup>
  <ActionSheet
    v-if="asked"
    open
    :title="asked.name"
    :detail="asked.deletion"
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="t('common.delete')"
    done-tone="alarm"
    @update:open="asked = null"
    @done="emit('delete', asked.recipe)"
  />
</template>
