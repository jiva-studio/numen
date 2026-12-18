<script setup lang="ts">
/**
 * The recipes the index keeps vectors of, one row each: the name of the search source, the width of its vectors and
 * the space they take. The recipe search uses now is first and says so; every other row has a button that deletes its
 * vectors, emitted as `delete`. `deleting` is the recipe being deleted, empty while none is.
 */
import { computed } from 'vue'
import { Button } from '@numen/ui'
import { getRecipeRows } from '../../lib/getRecipeRows'
import type { VectorRecipe } from '@/entities/semantic-search'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ recipes: readonly VectorRecipe[]; deleting: string }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ delete: [recipe: string] }>()

/* --------------------------------- State ---------------------------------- */
const rows = computed(() => getRecipeRows(props.recipes))
</script>

<template>
  <section v-if="rows.length > 0" class="vector-recipes">
    <h2 class="vector-recipes__title">{{ WORDS.vectors }}</h2>
    <ul class="vector-recipes__list">
      <li
        v-for="row in rows"
        :key="row.recipe"
        class="vector-recipes__row"
        data-testid="vector-recipe"
      >
        <span class="vector-recipes__name">{{ row.name }}</span>
        <span class="vector-recipes__detail">{{ row.detail }}</span>
        <span v-if="row.isCurrent" class="vector-recipes__action vector-recipes__detail">
          {{ WORDS.current }}
        </span>
        <Button
          v-else
          class="vector-recipes__action"
          variant="outline"
          :disabled="props.deleting !== ''"
          :aria-label="WORDS.deleteLabel(row.name)"
          data-testid="delete-recipe"
          @click="emit('delete', row.recipe)"
        >
          {{ props.deleting === row.recipe ? WORDS.deleting : WORDS.delete }}
        </Button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.vector-recipes__title {
  margin: 0 0.25rem 0.5rem;
  color: var(--numen-hushed);
  font-size: 0.8125rem;
  font-weight: normal;
}

.vector-recipes__list {
  margin: 0;
  padding: 0;
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  list-style: none;
}

.vector-recipes__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 0.25rem 0.75rem;
  align-items: center;
  padding: 1rem;
}

.vector-recipes__name {
  font-weight: var(--numen-weight-semibold);
}

.vector-recipes__detail {
  color: var(--numen-hushed);
  font-size: 0.8125rem;
}

.vector-recipes__action {
  grid-row: 1 / span 2;
  grid-column: 2;
}
</style>
