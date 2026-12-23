<script setup lang="ts">
/** The foot of a menu sheet: its seldom used actions side by side, each an icon and its words, then what `end` draws. */
import type { FunctionalComponent } from 'vue'
import type { SheetFootAction } from './ActionSheet.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ actions: readonly SheetFootAction[]; end?: FunctionalComponent | undefined }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string] }>()
</script>

<template>
  <div class="numen sheet-foot">
    <button
      v-for="action in actions"
      :key="action.id"
      type="button"
      class="sheet-button-numen sheet-foot__button"
      :data-testid="action.testId"
      @click="emit('act', action.id)"
    >
      <component :is="action.icon" :size="18" aria-hidden="true" />
      {{ action.text }}
    </button>
    <component :is="end" v-if="end" />
  </div>
</template>

<style scoped>
.sheet-foot {
  display: flex;
  gap: var(--numen-sheet-inset);
  padding-block-start: var(--numen-sheet-inset);
}
</style>
