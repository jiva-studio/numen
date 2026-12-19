<script setup lang="ts">
/** Confirms the new plan and when its billing adjustment applies. */
import { computed } from 'vue'
import { ConfirmDialog } from '@numen/ui'
import { getOfferLine, getOfferName, type PlanOffer } from '../lib/subscriptionView'
import { WORDS as words } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  offer: PlanOffer
  currentLine: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'confirm'): void
  (event: 'cancel'): void
}>()

/* --------------------------------- State ---------------------------------- */
const facts = computed(() => [
  { name: words.nowFact, text: props.currentLine },
  { name: words.newPlanFact, text: getOfferLine(props.offer) },
  ...(props.offer.isChargedNow === undefined
    ? []
    : [
        props.offer.isChargedNow
          ? { name: words.chargedNowFact, text: words.chargedNowText }
          : { name: words.nextInvoiceFact, text: words.nextInvoiceText },
      ]),
])
const name = computed(() => getOfferName(props.offer))
</script>

<template>
  <ConfirmDialog
    :label="words.switchQuestion(name)"
    :close-label="words.closeDialog"
    :confirm-text="words.switchTo(name)"
    :cancel-text="words.cancelSwitch"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <dl class="subscription__facts">
      <template v-for="fact in facts" :key="fact.name">
        <dt>{{ fact.name }}</dt>
        <dd>{{ fact.text }}</dd>
      </template>
    </dl>
  </ConfirmDialog>
</template>
