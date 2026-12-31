<script setup lang="ts">
/** One kind of data a permission is for, and who receives it on a second line. */
import type { PermissionRow } from './PermissionCard.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<PermissionRow>()
</script>

<template>
  <div class="permission-row">
    <component :is="icon" class="permission-row__icon" aria-hidden="true" />
    <dt>{{ data }}</dt>
    <dd class="permission-row__receiver">{{ receiver }}</dd>
  </div>
</template>

<style scoped>
.permission-row {
  display: grid;
  grid-template-columns: 1.25rem minmax(0, 1fr);
  column-gap: 0.875rem;
  align-items: center;
  padding-block: 0.4375rem;
}

.permission-row__icon {
  grid-row: span 2;
  inline-size: 1.25rem;
  block-size: 1.25rem;
  color: var(--numen-accent);
}

.permission-row__receiver {
  margin: 0;
  color: var(--numen-hushed);
  font-size: 0.875em;
}
</style>
