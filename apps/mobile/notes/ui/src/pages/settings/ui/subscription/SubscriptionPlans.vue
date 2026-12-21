<script setup lang="ts">
/**
 * The plans Numen Account sells, for a month or for a year: the period is chosen in a segmented control above the
 * list, the yearly one with its saving, and the prices change in place. The current plan is marked and not offered. A
 * tap on another asks first, in a sheet that says the price and that the subscription renews by itself; its button
 * buys the plan, or switches to it.
 */
import { computed } from 'vue'
import { ActionSheet, PageNote, SegmentedControl, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import type { SubscriptionState } from '../../model/useSubscription'
import type { SubscriptionPlan } from '@/entities/subscription'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sub: SubscriptionState }>()

/* --------------------------------- State ---------------------------------- */
const { isYearly, asked, plans } = props.sub.state
const isChange = computed(() => props.sub.state.subscription.value?.state === 'active')
const shown = computed(() => plans.value.filter((one) => one.isYearly === isYearly.value))
const periods = computed(() => [
  { id: 'monthly', text: WORDS.monthly },
  { id: 'yearly', text: WORDS.yearly, badge: props.sub.saving.value },
])
const period = computed({
  get: () => (isYearly.value ? 'yearly' : 'monthly'),
  set: (id) => {
    isYearly.value = id === 'yearly'
  },
})
const askedName = computed(() => (asked.value ? WORDS.planName(asked.value.size, asked.value.isYearly) : ''))

/* -------------------------------- Helpers --------------------------------- */
function isCurrent(plan: SubscriptionPlan): boolean {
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
      :title="plan.size"
      :detail="isCurrent(plan) ? WORDS.currentPlan : ''"
      :value="plan.price"
      :is-static="isCurrent(plan)"
      data-testid="plan"
      @open="asked = plan"
    />
  </SettingsGroup>

  <PageNote v-if="sub.state.problem.value" tone="alarm" role="alert">{{ sub.state.problem.value }}</PageNote>

  <ActionSheet
    v-if="asked"
    open
    :title="isChange ? WORDS.switchQuestion(askedName) : askedName"
    :detail="WORDS.autoRenew(asked.price)"
    :items="[]"
    :cancel-label="WORDS.cancel"
    :done-label="isChange ? WORDS.switchTo(askedName) : WORDS.subscribe"
    @update:open="asked = null"
    @done="sub.applyAskedPlan"
  />
</template>

<style scoped>
.subscription-plans__period {
  margin-block-end: 1.5rem;
}
</style>
