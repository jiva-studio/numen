<script setup lang="ts">
/**
 * What the person said in a chat: their text in a bubble at the end of the
 * line, no wider than four fifths of it. The text is the default slot.
 */
</script>

<template>
  <div class="numen message-bubble"><slot /></div>
</template>

<style scoped>
.message-bubble {
  align-self: flex-end;
  box-sizing: border-box;
  max-inline-size: 80%;
  padding: 0.625rem 0.875rem;
  border-radius: var(--numen-radius-bubble);
  background: var(--numen-bubble-bg);
  color: var(--numen-bubble-fg);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-relaxed);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
