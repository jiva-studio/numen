<script setup lang="ts">
/**
 * Storage usage progress bar and formatted usage text.
 */
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  usage: string
  usedPercent: number
  isFull: boolean
}>()
</script>

<template>
  <div class="subscription__meter" :class="{ 'subscription__meter--full': isFull }">
    <div
      role="progressbar"
      class="subscription__meter-bar"
      :aria-label="words.usagePercentName"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="usedPercent"
    >
      <div class="subscription__meter-fill" :style="{ inlineSize: `${usedPercent}%` }" />
    </div>
    <span class="subscription__usage">{{ usage }}</span>
  </div>
</template>
