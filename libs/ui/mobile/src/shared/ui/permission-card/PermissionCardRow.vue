<script setup lang="ts">
/** One kind of data a permission is for, and who receives it, on a second line where one is too narrow for both. */
import type { PermissionRow } from './PermissionCard.types'

/* --------------------------------- Props ---------------------------------- */
defineProps<PermissionRow>()
</script>

<template>
  <div class="permission-row">
    <component :is="icon" class="permission-row__icon" aria-hidden="true" />
    <dt class="permission-row__data">{{ data }}</dt>
    <dd class="permission-row__receiver">{{ receiver }}</dd>
  </div>
</template>

<style scoped>
.permission-row {
  display: flex;
  flex-wrap: wrap;
  align-content: center;
  align-items: center;
  column-gap: 0.75rem;
  box-sizing: border-box;
  min-block-size: 2.625rem;
  padding-block: 0.25rem;
}

.permission-row__icon {
  flex: none;
  inline-size: 1.25rem;
  block-size: 1.25rem;
  color: var(--numen-accent);
}

.permission-row__data {
  flex: 1 0 auto;
  max-inline-size: calc(100% - 2rem);
}

.permission-row__receiver {
  margin: 0;
  margin-inline-start: auto;
  color: var(--numen-hushed);
  text-align: end;
}
</style>
