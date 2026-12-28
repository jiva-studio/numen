<script setup lang="ts">
/** The used part of the allowance as a square that fills with a wave, the percent over it; a tap opens its page. */
import { computed } from 'vue'
import { WaveFill } from '@numen/mobile-ui'
import { getResetDay, type Usage } from '@/entities/usage'
import { t } from '@/shared/lib/t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ usage: Usage }>()

/* --------------------------------- State ---------------------------------- */
const label = computed(() => t('vaults.usage', { percent: props.usage.percent, day: getResetDay(props.usage) }))
</script>

<template>
  <button
    type="button"
    class="sheet-button-numen usage-button"
    :aria-label="label"
    data-testid="open-usage"
  >
    <WaveFill :percent="usage.percent" />
    <span class="usage-button__percent">{{ usage.percent }}</span>
  </button>
</template>

<style scoped>
.usage-button {
  position: relative;
  flex: none;
  inline-size: 3rem;
  padding: 0;
}

.usage-button__percent {
  position: relative;
  font-variant-numeric: tabular-nums;
}
</style>
