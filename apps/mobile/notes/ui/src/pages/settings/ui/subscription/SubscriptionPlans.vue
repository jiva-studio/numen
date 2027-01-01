<script setup lang="ts">
/**
 * The plans Numen Account sells, for a month or for a year: the period is chosen in a segmented control above the
 * list, the yearly one with its saving, and the prices change in place. Each plan says what it gives in a month; the
 * current plan, and the one that follows it at the end of the period, are marked and not offered. A tap on another asks
 * first, in a sheet that says when a change takes effect, the price, that the subscription renews by itself and how to
 * cancel it; its button starts the purchase, and no plan takes a tap while one
 * runs. A plan chosen on the page of the app in the store is asked about in the same way, once it can be bought. The
 * prices are of the store: a placeholder stands for the plans until they are known, and a card says why none can be
 * bought, unless the phone cannot buy at all. A store account that already pays for another identity is offered no plans.
 */
import { computed, watch } from 'vue'
import { ActionSheet, SegmentedControl, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { formatBytes, reportFailure, runInBackground } from '@numen/ui'
import { formatSubscriptionDate } from '@/entities/subscription'
import {
  PurchaseNoticeCard,
  useAskedPlan,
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
const { isYearly, chosenPlan, canChangePlan: isChange } = props.sub.state
const { storeName, offers, notice, isPaidForOtherIdentity, isBusy } = props.sub.purchase
const plans = computed(() => offers.value ?? [])
const asked = useAskedPlan(props.sub.purchase, chosenPlan)
const date = computed(() => formatSubscriptionDate(props.sub.state.subscription.value?.date ?? ''))
const listTitle = computed(() => (isChange.value ? '' : t('settings.subscription.choosePlan')))
const shown = computed(() => plans.value.filter((one) => one.isYearly === isYearly.value))
const awaitedCount = computed(
  () => props.sub.state.plans.value.filter((one) => one.storeProduct && one.isYearly === isYearly.value).length,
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
/** A phone the store sells nothing on gets no card; a purchase it then refuses does. */
const shownNotice = computed(() =>
  notice.value?.reason === 'billingUnavailable' && plans.value.length === 0
    ? undefined
    : notice.value,
)
const askedName = computed(() => asked.value?.name ?? '')

/* --------------------------------- Hooks ---------------------------------- */
useOfferRefresh(props.sub.purchase, () => props.sub.state.plans.value)
watch(
  asked,
  (plan) => {
    if (plan) isYearly.value = plan.isYearly
  },
  { immediate: true },
)

/* -------------------------------- Handlers -------------------------------- */
function onChoose(plan: OfferedPlan): void {
  if (!isBusy.value) asked.value = plan
}

function onSubscribe(): void {
  if (asked.value) runInBackground(props.sub.purchase.start(asked.value), reportFailure)
}

/* -------------------------------- Helpers --------------------------------- */
function getDetail(plan: OfferedPlan): string {
  if (plan.standing === 'current') return t('settings.subscription.currentPlan')
  if (plan.standing === 'next') return t('settings.subscription.startsOn', { date: date.value })
  return t('settings.subscription.planDetail', { multiple: plan.usageMultiple, size: formatBytes(plan.quotaBytes) })
}

function getQuestionText({ price, start, isYearly: isForYear }: OfferedPlan): string {
  const renewal = t('settings.subscription.autoRenew', { price, period: isForYear ? 'year' : 'month' })
  return start ? `${t('settings.subscription.changeStart', { start, date: date.value })} ${renewal}` : renewal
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
    <PlansPlaceholder v-if="!offers" :title="listTitle" :count="awaitedCount" data-testid="plans-placeholder" />
    <SettingsGroup v-else :title="listTitle">
      <ValueRow
        v-for="plan in shown"
        :key="plan.id"
        :title="plan.name"
        :detail="getDetail(plan)"
        :value="plan.price"
        :value-detail="plan.isYearly ? t('settings.subscription.perYear') : t('settings.subscription.perMonth')"
        is-choice
        :is-static="plan.standing !== undefined"
        :aria-disabled="isBusy || undefined"
        data-testid="plan"
        @open="onChoose(plan)"
      />
    </SettingsGroup>
  </template>
  <PurchaseNoticeCard v-if="shownNotice" :notice="shownNotice" :store="storeName" />

  <ActionSheet
    v-if="asked"
    open
    :title="isChange ? t('settings.subscription.switchQuestion', { name: askedName }) : askedName"
    :detail="getQuestionText(asked)"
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
