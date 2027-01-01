<script setup lang="ts">
import { Spinner } from '@numen/ui'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ text: string; isRunning: boolean }>()
</script>

<template>
  <p class="answer-card__step" :class="{ 'answer-card__step--running': isRunning }">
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
  font-size: var(--numen-phone-text);
}

.answer-card__step span {
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.answer-card__step--running {
  min-block-size: var(--numen-float-size);
  margin: 0;
}
</style>
