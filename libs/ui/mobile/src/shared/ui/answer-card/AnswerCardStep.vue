<script setup lang="ts">
import { Spinner } from '@numen/ui'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ text: string; isRunning: boolean }>()
</script>

<template>
  <p class="answer-card__step">
    <Spinner v-if="isRunning" />
    <span>{{ text }}</span>
  </p>
</template>

<style scoped>
.answer-card__step {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0.75rem 0 0;
  color: var(--numen-hushed);
  font-size: 0.9375rem;
}
</style>
