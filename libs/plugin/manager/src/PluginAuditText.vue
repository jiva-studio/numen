<script setup lang="ts">
/** A text of a code audit, with the parts between backticks drawn as code. */
import { computed } from 'vue'
import { splitAuditText } from './audit'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  text: string
}>()

/* --------------------------------- State ---------------------------------- */
const pieces = computed(() => splitAuditText(props.text))
</script>

<template>
  <template v-for="(piece, index) in pieces" :key="index">
    <code v-if="piece.isCode" class="plugin-audit-text__code">{{ piece.text }}</code>
    <template v-else>{{ piece.text }}</template>
  </template>
</template>

<style scoped>
.plugin-audit-text__code {
  padding: 0.0625rem 0.25rem;
  border-radius: var(--numen-radius-tight);
  background-color: var(--numen-code-bg);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-text-1);
  overflow-wrap: anywhere;
}
</style>
