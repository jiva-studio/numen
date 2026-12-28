<script setup lang="ts">
/**
 * Renewal and payment actions shown beneath the subscription summary rows.
 */
import { Button } from '@numen/ui'
import { getOfferName, type PlanOffer } from '../lib/subscriptionView'
import { t } from '../../lib/t'

/* --------------------------------- Props ---------------------------------- */
defineProps<{
  canUpdatePayment: boolean
  canRenew: boolean
  isEnded: boolean
  renewOffer?: PlanOffer | undefined
  hasBuyOffers: boolean
  canLinkKey: boolean
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{
  (event: 'manage'): void
  (event: 'subscribe-again'): void
  (event: 'buy', offer: PlanOffer): void
  (event: 'choose-another'): void
  (event: 'link-key'): void
}>()

/* -------------------------------- Handlers -------------------------------- */
function onManage(): void {
  emit('manage')
}

function onSubscribeAgain(): void {
  emit('subscribe-again')
}

function onBuy(offer: PlanOffer): void {
  emit('buy', offer)
}

function onChooseAnother(): void {
  emit('choose-another')
}

function onLinkKey(): void {
  emit('link-key')
}
</script>

<template>
  <div v-if="canUpdatePayment" class="subscription__actions">
    <Button type="button" @click="onManage">{{ t('payment.updateMethod') }}</Button>
  </div>
  <div v-if="canRenew" class="subscription__actions">
    <Button type="button" @click="onSubscribeAgain">{{ t('renewal.renew') }}</Button>
  </div>
  <div v-if="isEnded" class="subscription__actions">
    <Button v-if="renewOffer !== undefined" type="button" @click="onBuy(renewOffer)">
      {{ t('renewal.renewPlan', { name: getOfferName(renewOffer) }) }}
    </Button>
    <button v-if="hasBuyOffers" type="button" class="subscription__link" @click="onChooseAnother">
      {{ t('plans.chooseAnother') }}
    </button>
    <button v-if="canLinkKey" type="button" class="subscription__link" @click="onLinkKey">
      {{ t('key.have') }}
    </button>
  </div>
</template>
