<script setup lang="ts">
/**
 * The recipes the index keeps vectors of, one row each: the name of the search source, the width of its
 * vectors and the space they take. The recipe search uses now is first and says so; every other row
 * has a button that deletes its vectors. Nothing is drawn while the index keeps no vectors. `deleting` is the recipe being deleted, empty while none is.
 */
import { computed } from 'vue'
import { Button, IslandCard } from '@numen/ui'
import SettingRow from '@/shared/ui/setting-row/SettingRow.vue'
import { getRecipeRows } from '../../lib/getRecipeRows'
import type { VectorRecipe } from '../../lib/types'
import { t } from '@/shared/lib/t'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{
  recipes: readonly VectorRecipe[]
  deleting: string
  problem: string
}>()

const emit = defineEmits<{
  (e: 'delete', recipe: string): void
}>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => getRecipeRows(props.recipes))
</script>

<template>
  <IslandCard v-if="rows.length > 0 || props.problem !== ''" :title="t('vectors.title')">
    <SettingRow
      v-for="(row, index) in rows"
      :key="row.recipe"
      :at="`vector-recipe-${index}`"
      :name="row.name"
      :detail="row.detail"
    >
      <span v-if="row.isCurrent" class="vector-recipes__current">{{ t('vectors.inUse') }}</span>
      <Button
        v-else
        variant="outline"
        :disabled="props.deleting !== ''"
        :aria-label="t('vectors.deleteOf', { name: row.name })"
        @click="emit('delete', row.recipe)"
      >
        {{ props.deleting === row.recipe ? t('vectors.deleting') : t('common.delete') }}
      </Button>
    </SettingRow>
    <p v-if="props.problem !== ''" class="vector-recipes__problem" role="alert">
      {{ props.problem }}
    </p>
  </IslandCard>
</template>

<style scoped>
.vector-recipes__current {
  color: var(--numen-hushed);
  font-size: var(--numen-text-1);
}

.vector-recipes__problem {
  margin: 0;
  padding-block: 0.5rem;
  color: var(--numen-alarm);
  font-size: var(--numen-text-1);
}
</style>
