<script setup lang="ts">
/**
 * Syntax-highlighted SQL or JSON property value block.
 */
import type { FormattedProperty } from '../types'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  tokens: NonNullable<FormattedProperty['tokens']>
}>()
</script>

<template>
  <pre class="log-row__code"><code><span
    v-for="(tok, idx) in tokens"
    :key="idx"
    :class="`log-row__token--${tok.kind}`"
  >{{ tok.text }}</span></code></pre>
</template>
