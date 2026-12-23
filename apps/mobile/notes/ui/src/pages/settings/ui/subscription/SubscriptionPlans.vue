<script setup lang="ts">
/**
 * The plans Numen Account sells, for a month or for a year: the period is chosen in a segmented control above the
 * list, the yearly one with its saving, and the prices change in place. Each plan says what it gives in a month; the
 * current plan is marked and not offered. A tap on another asks first, in a sheet that says the price, that the
 * subscription renews by itself and how to cancel it; its button starts the purchase, and no plan takes a tap while one
 * runs. A phone whose identity has no backup is asked for the check of the recovery words before Google opens. The prices
 * are of Google Play: a placeholder stands for the plans until they are known, and a text says why none can be bought.
 */
import { computed, shallowRef } from 'vue'
import { ActionSheet, PageNote, SegmentedControl, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { STORE_PURCHASE_WORDS, useOfferRefresh, type OfferedPlan } from '@/features/store-purchase'
import { getSavingText } from '../../lib/saving'
import type { SubscriptionState } from '../../model/useSubscription'
import { WORDS } from '../../words'
import PlansPlaceholder from './PlansPlaceholder.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sub: SubscriptionState }>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ 'open-words': [] }>()

/* --------------------------------- State ---------------------------------- */
const { isYearly } = props.sub.state
const { offers, notice, isBusy, backup } = props.sub.purchase
const { isAsked: isBackupAsked } = backup
const plans = computed(() => offers.value ?? [])
const asked = shallowRef<OfferedPlan | null>(null)
const isChange = computed(() => props.sub.state.subscription.value?.state === 'active')
const shown = computed(() => plans.value.filter((one) => one.isYearly === isYearly.value))
const awaitedCount = computed(
  () => props.sub.state.plans.value.filter((one) => one.googlePlay && one.isYearly === isYearly.value).length,
)
const periods = computed(() => [
  { id: 'monthly', text: WORDS.monthly },
  { id: 'yearly', text: WORDS.yearly, badge: getSavingText(plans.value) },
])
const period = computed({
  get: () => (isYearly.value ? 'yearly' : 'monthly'),
  set: (id) => {
    isYearly.value = id === 'yearly'
  },
})
const noticeText = computed(() => (notice.value ? STORE_PURCHASE_WORDS[notice.value] : ''))
const isWithoutPlans = computed(() => notice.value === 'unavailable' || notice.value === 'unconfirmed')
const askedName = computed(() => (asked.value ? WORDS.planName(asked.value.name, asked.value.isYearly) : ''))

/* --------------------------------- Hooks ---------------------------------- */
useOfferRefresh(props.sub.purchase, () => props.sub.state.plans.value)

/* -------------------------------- Handlers -------------------------------- */
function onChoose(plan: OfferedPlan): void {
  if (!isBusy.value) asked.value = plan
}

function onSubscribe(): void {
  if (asked.value) runInBackground(props.sub.purchase.start(asked.value), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
function isCurrent(plan: OfferedPlan): boolean {
  return isChange.value && plan.id === props.sub.plan.value?.id
}
</script>

<template>
  <PageNote v-if="isWithoutPlans" role="status">{{ noticeText }}</PageNote>
  <template v-else>
    <SegmentedControl
      v-model="period"
      class="subscription-plans__period"
      :label="WORDS.billingPeriod"
      :segments="periods"
    />
    <PlansPlaceholder v-if="!offers" :count="awaitedCount" data-testid="plans-placeholder" />
    <SettingsGroup v-else :title="isChange ? WORDS.changePlan : WORDS.choosePlan">
      <ValueRow
        v-for="plan in shown"
        :key="plan.id"
        :title="plan.name"
        :detail="isCurrent(plan) ? WORDS.currentPlan : WORDS.planDetail(plan.usageMultiple, plan.size)"
        :value="WORDS.pricePerPeriod(plan.price, plan.isYearly)"
        :is-static="isCurrent(plan)"
        :aria-disabled="isBusy || undefined"
        data-testid="plan"
        @open="onChoose(plan)"
      />
    </SettingsGroup>
    <PageNote v-if="noticeText" role="status">{{ noticeText }}</PageNote>
  </template>

  <ActionSheet
    v-if="asked"
    open
    :title="isChange ? WORDS.switchQuestion(askedName) : askedName"
    :detail="WORDS.autoRenew(WORDS.pricePerPeriod(asked.price, asked.isYearly))"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="isChange ? WORDS.switchTo(askedName) : WORDS.subscribe"
    @done="onSubscribe"
    @update:open="asked = null"
  />
  <ActionSheet
    v-model:open="isBackupAsked"
    :title="STORE_PURCHASE_WORDS.backupFirstTitle"
    :detail="STORE_PURCHASE_WORDS.backupFirstText"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="WORDS.checkWords"
    @done="emit('open-words')"
    @cancel="backup.drop"
  />
</template>

<style scoped>
.subscription-plans__period {
  margin-block-end: 1.5rem;
}
</style>
