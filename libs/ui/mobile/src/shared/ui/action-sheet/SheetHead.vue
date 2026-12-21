<script setup lang="ts">
/** The head of an action sheet: its title and, under it, a quieter line, both centred; hidden, for a screen reader only. */
import { DialogDescription, DialogTitle } from 'reka-ui'

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; detail: string; isHidden?: boolean }>(), { isHidden: false })
</script>

<template>
  <div class="numen sheet-head" :class="{ 'sheet-head--hidden': isHidden }">
    <DialogTitle class="sheet-head__title">{{ title }}</DialogTitle>
    <DialogDescription v-if="detail" class="sheet-head__detail">{{ detail }}</DialogDescription>
  </div>
</template>

<style scoped>
.sheet-head {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  align-items: center;
  margin: 0 0.75rem 0.5rem;
  text-align: center;
}

.sheet-head--hidden {
  position: absolute;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  margin: 0;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.sheet-head__title {
  margin: 0;
  font-size: var(--numen-phone-text);
  font-weight: var(--numen-weight-semibold);
}

.sheet-head__detail {
  margin: 0;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}
</style>
