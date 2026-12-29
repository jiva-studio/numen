<script setup lang="ts">
/**
 * The plans Numen Account sells, for a month or for a year: the period is chosen in a segmented control above the
 * list, the yearly one with its saving, and the prices change in place. Each plan says what it gives in a month; the
 * current plan is marked and not offered. A tap on another asks first, in a sheet that says the price, that the
 * subscription renews by itself and how to cancel it; its button starts the purchase, and no plan takes a tap while one
 * runs. The prices are of Google Play: a placeholder stands for the plans until they are known, and a card says why none
 * can be bought, unless the phone cannot buy at all. A Google account that already pays for another identity is offered no plans.
 */
import { computed, shallowRef } from 'vue'
import { ActionSheet, SegmentedControl, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { formatBytes, reportFailure, runInBackground } from '@numen/ui'
import {
  PurchaseNoticeCard,
  useOfferRefresh,
  type OfferedPlan,
} from '@/features/store-purchase'
import { t } from '@/shared/lib/t'
import { getSavingText } from '../../lib/saving'
import type { SubscriptionState } from '../../model/useSubscription'
import PlansPlaceholder from './PlansPlaceholder.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{ sub: SubscriptionState }>()

/* --------------------------------- State ---------------------------------- */
const { isYearly } = props.sub.state
const { offers, notice, isPaidForOtherIdentity, isBusy } = props.sub.purchase
const plans = computed(() => offers.value ?? [])
const asked = shallowRef<OfferedPlan | null>(null)
const isChange = computed(() => props.sub.state.subscription.value?.state === 'active')
const shown = computed(() => plans.value.filter((one) => one.isYearly === isYearly.value))
const awaitedCount = computed(
  () => props.sub.state.plans.value.filter((one) => one.googlePlay && one.isYearly === isYearly.value).length,
)
const periods = computed(() => [
  { id: 'monthly', text: t('settings.subscription.monthly') },
  { id: 'yearly', text: t('settings.subscription.yearly'), badge: getSavingText(plans.value) },
])
const period = computed({
  get: () => (isYearly.value ? 'yearly' : 'monthly'),
  set: (id) => {
    isYearly.value = id === 'yearly'
  },
})
const hasPlans = computed(() => !notice.value && !isPaidForOtherIdentity.value)
/** A phone Google Play sells nothing on gets no card; a purchase it then refuses does. */
const shownNotice = computed(() =>
  notice.value?.reason === 'billingUnavailable' && plans.value.length === 0
    ? undefined
    : notice.value,
)
const askedName = computed(() => asked.value?.name ?? '')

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
  <template v-if="hasPlans">
    <SegmentedControl
      v-model="period"
      class="subscription-plans__period"
      :label="t('settings.subscription.billingPeriod')"
      :segments="periods"
    />
    <PlansPlaceholder v-if="!offers" :count="awaitedCount" data-testid="plans-placeholder" />
    <SettingsGroup v-else :title="isChange ? t('settings.subscription.changePlan') : t('settings.subscription.choosePlan')">
      <ValueRow
        v-for="plan in shown"
        :key="plan.id"
        :title="plan.name"
        :detail="isCurrent(plan) ? t('settings.subscription.currentPlan') : t('settings.subscription.planDetail', { multiple: plan.usageMultiple, size: formatBytes(plan.quotaBytes) })"
        :value="plan.price"
        :value-detail="plan.isYearly ? t('settings.subscription.perYear') : t('settings.subscription.perMonth')"
        :is-static="isCurrent(plan)"
        :aria-disabled="isBusy || undefined"
        data-testid="plan"
        @open="onChoose(plan)"
      />
    </SettingsGroup>
  </template>
  <PurchaseNoticeCard v-if="shownNotice" :notice="shownNotice" />

  <ActionSheet
    v-if="asked"
    open
    :title="isChange ? t('settings.subscription.switchQuestion', { name: askedName }) : askedName"
    :detail="
      t('settings.subscription.autoRenew', { price: asked.price, period: asked.isYearly ? 'year' : 'month' })
    "
    :items="[]"
    :cancel-label="t('common.cancel')"
    :done-label="isChange ? t('settings.subscription.switchTo', { name: askedName }) : t('settings.subscription.subscribe')"
    @done="onSubscribe"
    @update:open="asked = null"
  />
</template>

<style scoped>
.subscription-plans__period {
  margin-block-end: 1.5rem;
}
</style>
