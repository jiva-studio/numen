<script setup lang="ts">
/**
 * An action in the header of a card: an icon and a word with no ground, the same as the actions in the
 * headers of the identity cards. Hover changes only its colour.
 */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isDisabled?: boolean }>()
</script>

<template>
  <button type="button" class="header-action" :disabled="isDisabled">
    <slot />
  </button>
</template>
