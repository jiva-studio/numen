<script setup lang="ts">
/** The small heading over a group of rows on a page. Its place is set by the page. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ title: string }>()
</script>

<template>
  <h2 class="numen group-heading">{{ title }}</h2>
</template>

<style scoped>
.group-heading {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  font-weight: var(--numen-weight-semibold);
}
</style>
