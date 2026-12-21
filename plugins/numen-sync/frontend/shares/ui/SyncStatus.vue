<script setup lang="ts">
/** The state of a vault or a folder in plain words, with a dot that is green, amber or red. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ text: string; tone: 'ok' | 'warning' | 'alarm' }>()
</script>

<template>
  <span class="sync-status" :class="`sync-status--${tone}`" role="status">
    <span class="sync-status__dot" aria-hidden="true" />
    {{ text }}
  </span>
</template>
