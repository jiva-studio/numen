<script setup lang="ts">
/** The actions of the page in front, side by side: a pill with its text, or a round button with only its icon. */
import { FloatingButton } from '../floating-button'
import type { FootAction } from './PageFoot.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ actions: readonly FootAction[] }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ act: [id: string] }>()
</script>

<template>
  <div class="numen page-foot-actions">
    <FloatingButton
      v-for="action in actions"
      :key="action.id"
      :label="action.label"
      :text="action.text ?? ''"
      :tone="action.tone ?? 'glass'"
      @click="emit('act', action.id)"
    >
      <component :is="action.icon" v-if="action.icon" :size="20" aria-hidden="true" />
    </FloatingButton>
  </div>
</template>

<style scoped>
.page-foot-actions {
  display: flex;
  gap: 0.75rem;
  min-inline-size: 0;
}
</style>
