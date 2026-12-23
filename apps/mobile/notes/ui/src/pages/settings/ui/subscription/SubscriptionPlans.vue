<script setup lang="ts">
/**
 * The plans Numen Account sells, for a month or for a year: the period is chosen in a segmented control above the
 * list, the yearly one with its saving, and the prices change in place. Each plan says what it gives in a month; the
 * current plan is marked and not offered. A tap on another asks first, in a sheet that says the price, that the
 * subscription renews by itself and how to cancel it. No payment is connected yet: its button only closes the sheet.
 */
import { computed, shallowRef } from 'vue'
import { ActionSheet, SegmentedControl, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { OfferedPlan } from '@/features/store-purchase'
import { getSavingText } from '../../lib/saving'
import type { SubscriptionState } from '../../model/useSubscription'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sub: SubscriptionState }>()

/* --------------------------------- State ---------------------------------- */
const { isYearly } = props.sub.state
const plans = computed(() => props.sub.purchase.offers.value ?? [])
const asked = shallowRef<OfferedPlan | null>(null)
const isChange = computed(() => props.sub.state.subscription.value?.state === 'active')
const shown = computed(() => plans.value.filter((one) => one.isYearly === isYearly.value))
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
const askedName = computed(() => (asked.value ? WORDS.planName(asked.value.name, asked.value.isYearly) : ''))

/* -------------------------------- Helpers --------------------------------- */
function isCurrent(plan: OfferedPlan): boolean {
  return isChange.value && plan.id === props.sub.plan.value?.id
}
</script>

<template>
  <SegmentedControl
    v-model="period"
    class="subscription-plans__period"
    :label="WORDS.billingPeriod"
    :segments="periods"
  />
  <SettingsGroup :title="isChange ? WORDS.changePlan : WORDS.choosePlan">
    <ValueRow
      v-for="plan in shown"
      :key="plan.id"
      :title="plan.name"
      :detail="isCurrent(plan) ? WORDS.currentPlan : WORDS.planDetail(plan.usageMultiple, plan.size)"
      :value="WORDS.pricePerPeriod(plan.price, plan.isYearly)"
      :is-static="isCurrent(plan)"
      data-testid="plan"
      @open="asked = plan"
    />
  </SettingsGroup>

  <ActionSheet
    v-if="asked"
    open
    :title="isChange ? WORDS.switchQuestion(askedName) : askedName"
    :detail="WORDS.autoRenew(WORDS.pricePerPeriod(asked.price, asked.isYearly))"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="isChange ? WORDS.switchTo(askedName) : WORDS.subscribe"
    @update:open="asked = null"
  />
</template>

<style scoped>
.subscription-plans__period {
  margin-block-end: 1.5rem;
}
</style>
