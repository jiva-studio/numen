<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
defineProps<{ text: string; isError: boolean }>()
</script>

<template>
  <p
    v-if="text"
    class="numen field-message"
    :class="{ 'field-message--error': isError }"
    :role="isError ? 'alert' : 'status'"
  >
    {{ text }}
  </p>
</template>

<style scoped>
.field-message {
  margin: 0;
  line-height: var(--numen-line-height);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
  overflow-wrap: anywhere;
}

.field-message--error {
  color: var(--numen-alarm);
}
</style>
