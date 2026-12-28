<script setup lang="ts">
/**
 * The end of a session: nothing left to ask today, and what was answered.
 */
import { Button } from '@numen/ui'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  done: number
}>()

/* --------------------------------- Events --------------------------------- */
defineEmits<{ (event: 'leave'): void }>()
</script>

<template>
  <section class="finished">
    <h1 class="finished__transcript">{{ t('session.nothingLeft') }}</h1>
    <p class="finished__count">{{ t('session.answered', { count: done }) }}</p>
    <Button variant="outline" @click="$emit('leave')">{{ t('session.backToDecks') }}</Button>
  </section>
</template>

<style scoped>
.finished {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--numen-inset);
}

.finished__transcript {
  margin: 0;
  font-size: var(--numen-display-size);
  font-weight: var(--numen-weight-semibold);
}

.finished__count {
  margin: 0;
  color: var(--numen-hushed);
}
</style>
