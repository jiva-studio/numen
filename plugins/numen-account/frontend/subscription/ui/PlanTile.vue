<script setup lang="ts">
/**
 * One selectable plan tile inside the plan picker dialog.
 */
import { getBilledText, type PlanOffer } from '../lib/subscriptionView'
import { t } from '../../lib/t'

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
    <span v-if="isCurrent" class="plan-tile__mark">{{ t('plan.current') }}</span>
    <span v-else-if="isRecommendedAllowed && offer.isRecommended" class="plan-tile__mark">
      {{ t('plans.recommended') }}
    </span>
    <span class="plan-tile__name">{{ offer.name }}</span>
    <ul class="plan-tile__fits">
      <li v-if="offer.usageMultiple">{{ t('plan.usage', { count: offer.usageMultiple }) }}</li>
      <li>{{ t('plan.storage', { size: offer.size }) }}</li>
    </ul>
    <span class="plan-tile__cost">
      <span class="plan-tile__price">
        {{ offer.price }}&nbsp;
        <small>{{ t('plan.perMonth') }}</small>
      </span>
      <span class="plan-tile__billed">{{ getBilledText(offer) || t('plan.billedMonthly') }}</span>
    </span>
  </button>
</template>
