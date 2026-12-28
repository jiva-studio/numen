<script setup lang="ts">
/**
 * Storage usage progress bar and formatted usage text.
 */
import { t } from '../../lib/t'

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
      :aria-label="t('storage.used')"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="usedPercent"
    >
      <div class="subscription__meter-fill" :style="{ inlineSize: `${usedPercent}%` }" />
    </div>
    <span class="subscription__usage">{{ usage }}</span>
  </div>
</template>
