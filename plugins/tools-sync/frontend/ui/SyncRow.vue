<script setup lang="ts">
/**
 * A row of a card of the sync page: the name with the lines under it on the left, and what the person
 * does with it on the right. Rows follow each other with a rule between them.
 */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ name: string }>()
</script>

<template>
  <li class="sync-row">
    <div class="sync-row__label">
      <span class="sync-row__name">{{ name }}</span>
      <slot />
    </div>
    <div v-if="$slots['actions']" class="sync-row__actions"><slot name="actions" /></div>
  </li>
</template>
