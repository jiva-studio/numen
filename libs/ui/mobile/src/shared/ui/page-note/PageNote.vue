<script setup lang="ts">
/**
 * A line of text on a settings page, outside the groups: what the page is for, or what to do on it. It is set as the
 * quieter lines of the rows are, inset as the headings of the groups; in the alarm tone it says what went wrong.
 */

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ tone?: 'alarm' | undefined; isCentered?: boolean }>(), {
  tone: undefined,
  isCentered: false,
})
</script>

<template>
  <p
    class="numen page-note"
    :class="{ 'page-note--alarm': tone === 'alarm', 'page-note--centered': isCentered }"
  >
    <slot />
  </p>
</template>

<style scoped>
.page-note {
  margin: 0 var(--numen-sheet-row-pad) 1.5rem;
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-relaxed);
}

.page-note--alarm {
  color: var(--numen-alarm);
}

.page-note--centered {
  text-align: center;
}
</style>
