<script setup lang="ts">
/**
 * One selectable plan tile inside the plan picker dialog.
 */
import { getBilledText, RECOMMENDED_NAME, type PlanOffer } from '../lib/subscriptionView'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  offer: PlanOffer
  isPicked: boolean
  isCurrent: boolean
  isRecommendedAllowed: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'select'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onSelect(): void {
  emit('select')
}
</script>

<template>
  <button
    type="button"
    role="radio"
    class="plan-tile"
    :aria-checked="isPicked"
    :aria-label="offer.name"
    :disabled="isCurrent"
    @click="onSelect"
  >
    <span v-if="isCurrent" class="plan-tile__mark">{{ words.currentPlan }}</span>
    <span
      v-else-if="isRecommendedAllowed && offer.name === RECOMMENDED_NAME"
      class="plan-tile__mark"
    >
      {{ words.recommended }}
    </span>
    <span class="plan-tile__name">{{ offer.name }}</span>
    <ul class="plan-tile__fits">
      <li v-for="line in words.planGives[offer.name] ?? []" :key="line">{{ line }}</li>
      <li>{{ words.planStorage(offer.size) }}</li>
    </ul>
    <span class="plan-tile__cost">
      <span class="plan-tile__price">
        {{ offer.price }}&nbsp;
        <small>{{ words.perMonth }}</small>
      </span>
      <span class="plan-tile__billed">{{ getBilledText(offer) || words.billedMonthly }}</span>
    </span>
  </button>
</template>
