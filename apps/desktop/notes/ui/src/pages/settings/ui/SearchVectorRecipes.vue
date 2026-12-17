<script setup lang="ts">
/** The block of stored vectors on the Search page: the recipes the index keeps vectors of, read when it is drawn. */
import { runInBackground } from '@numen/ui'
import { useVectorRecipes, VectorRecipeList, type VectorRecipesApi } from '@/features/vector-recipes'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ api: VectorRecipesApi }>()

/* --------------------------------- State ---------------------------------- */
const { recipes, deleting, problem, remove } = useVectorRecipes(props.api)

/* -------------------------------- Handlers -------------------------------- */
function onDelete(recipe: string): void {
  runInBackground(remove(recipe), () => undefined)
}
</script>

<template>
  <VectorRecipeList
    :recipes="recipes"
    :deleting="deleting"
    :problem="problem"
    @delete="onDelete"
  />
</template>
