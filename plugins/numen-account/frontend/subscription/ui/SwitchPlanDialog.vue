<script setup lang="ts">
/** Confirms the new plan and when its billing adjustment applies. */
import { computed } from 'vue'
import { ConfirmDialog } from '@numen/ui'
import { getOfferLine, getOfferName, type PlanOffer } from '../lib/subscriptionView'
import { t } from '../../lib/t'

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
  { name: t('switch.now'), text: props.currentLine },
  { name: t('switch.newPlan'), text: getOfferLine(props.offer) },
  ...(props.offer.isChargedNow === undefined
    ? []
    : [
        props.offer.isChargedNow
          ? { name: t('switch.chargedNow'), text: t('switch.chargedNowText') }
          : { name: t('switch.nextInvoice'), text: t('switch.nextInvoiceText') },
      ]),
])
const name = computed(() => getOfferName(props.offer))
</script>

<template>
  <ConfirmDialog
    :label="t('switch.question', { name })"
    :close-label="t('dialog.close')"
    :confirm-text="t('switch.confirm', { name })"
    :cancel-text="t('dialog.cancel')"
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
