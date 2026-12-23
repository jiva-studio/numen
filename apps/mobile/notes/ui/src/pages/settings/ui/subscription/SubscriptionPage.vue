<script setup lang="ts">
/**
 * The page of the subscription, as Numen Account reads it. Without one, or after it expired: what Numen Sync gives and
 * the plans with the prices of Google Play, or, on a phone without an identity, the row that opens the page to create one.
 * With one: its plan, the date it renews or ends, unless its payment failed, and the space used. One bought in
 * Google Play, unless another person pays it, has rows that open its page there: renewing a cancelled one, updating the
 * payment method after a failed payment, managing it, and cancelling it, which asks first. Nothing is changed in the app.
 * A subscription bought elsewhere has no such row, and the page does not say where it is managed: Google Play forbids
 * leading to another way to pay. Always: the terms and the privacy policy, which open in the browser.
 * While it is not known whether there is a subscription, cards of the final size with skeletons stand in place of the
 * plan and of the rows under it, and what arrives after them fades in. The usage of the allowance is read when the page
 * opens, and shown with and without a subscription; until it is known its card has skeletons, except on a phone without
 * an identity, which has no allowance.
 * Changing the plan is not wired, so its row stays hidden; the page of plans is kept for it. Without a subscription, or
 * after it expired, a row restores a purchase, and a sheet gives the reason when nothing was restored; on a phone
 * without an identity the row opens the page to create one. The row is hidden while Google Play cannot be reached.
 */
import { computed, ref } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { useUsage, type UsageApi } from '@/entities/usage'
import { isStoreUnavailable, RestoreNoticeSheet } from '@/features/store-purchase'
import { getManageAddress } from '../../lib/googlePlay'
import type { SubscriptionState } from '../../model/useSubscription'
import { WORDS } from '../../words'
import SubscriptionPlaceholder from './SubscriptionPlaceholder.vue'
import SubscriptionPlans from './SubscriptionPlans.vue'
import UsageCard from './UsageCard.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sub: SubscriptionState
  legal: { readonly terms: string; readonly privacy: string }
  subscriptionsUrl: string
  usage: UsageApi
  wordsProblem: string
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [page: string]; 'open-words': []; 'open-link': [url: string] }>()

/* --------------------------------- State ---------------------------------- */
const current = computed(() => props.sub.state.subscription.value)
const { usage: used } = useUsage(props.usage, ref(true))
const isKnown = computed(() => current.value !== undefined)
const isAwaited = !isKnown.value
const isBuying = computed(() => current.value === null || current.value?.state === 'expired')
const isManagedInGooglePlay = computed(
  () => current.value?.store === 'googlePlay' && props.sub.state.choice.value?.role !== 'member',
)
const isPaymentFailed = computed(() => current.value?.state === 'paymentFailed' || current.value?.state === 'onHold')
const isCancelAsked = ref(false)
const isPlanChoiceShown = false
const planName = computed(() => {
  const plan = props.sub.plan.value
  return plan ? WORDS.planName(plan.name, plan.isYearly) : ''
})
const { isBusy, isPaidForOtherIdentity, notice, restore } = props.sub.purchase
const { notice: restoreNotice } = restore
const isRestoreShown = computed(() => isBuying.value && !(notice.value && isStoreUnavailable(notice.value)))
const restoreDetail = computed(() =>
  isPaidForOtherIdentity.value ? WORDS.moveSubscriptionDetail : WORDS.restorePurchasesDetail,
)
const cancelText = computed(() => WORDS.cancelText(current.value?.state === 'onHold' ? '' : (current.value?.date ?? '')))

/* -------------------------------- Handlers -------------------------------- */
function onRestore(): void {
  if (props.sub.hasNoIdentity.value) emit('open', 'account')
  else runInBackground(restore.start(), reportFailure)
}

function onManage(): void {
  emit('open-link', getManageAddress(props.subscriptionsUrl, props.sub.plan.value?.googlePlay?.productId ?? ''))
}
</script>

<template>
  <SubscriptionPlaceholder v-if="!isKnown" card="plan" data-testid="subscription-placeholder" />
  <PageNote v-else-if="isBuying" :class="{ 'subscription-page__arrived': isAwaited }">
    {{ WORDS.noSubscriptionText }}
  </PageNote>
  <SettingsGroup
    v-else-if="current"
    :title="WORDS.currentPlan"
    :class="{ 'subscription-page__arrived': isAwaited }"
  >
    <ValueRow :title="WORDS.plan" :value="planName" is-static />
    <ValueRow
      v-if="!isPaymentFailed"
      :title="current.state === 'cancelled' ? WORDS.ends : WORDS.renews"
      :detail="current.state === 'cancelled' ? WORDS.wontRenew : ''"
      :value="current.date"
      is-static
    />
    <ValueRow :title="WORDS.storage" :value="current.storage" is-static />
  </SettingsGroup>

  <UsageCard v-if="used || !sub.hasNoIdentity.value" :usage="used" />

  <SubscriptionPlaceholder v-if="!isKnown" card="actions" />
  <template v-else-if="isBuying">
    <SettingsGroup v-if="sub.hasNoIdentity.value">
      <ValueRow
        :title="WORDS.createIdentity"
        :detail="WORDS.createIdentityDetail"
        @open="emit('open', 'account')"
      />
    </SettingsGroup>
    <SubscriptionPlans v-else :sub="sub" @open-words="emit('open-words')" />
    <PageNote v-if="wordsProblem" tone="alarm" role="alert">{{ wordsProblem }}</PageNote>
  </template>
  <SettingsGroup v-else-if="isManagedInGooglePlay" :class="{ 'subscription-page__arrived': isAwaited }">
    <ValueRow v-if="isPaymentFailed" :title="WORDS.updatePaymentMethod" @open="onManage" />
    <ValueRow v-if="current?.state === 'cancelled'" :title="WORDS.renewPlan(planName)" @open="onManage" />
    <ValueRow v-else-if="isPlanChoiceShown" :title="WORDS.changePlan" @open="emit('open', 'plans')" />
    <ValueRow :title="WORDS.manageInStore" @open="onManage" />
    <ValueRow v-if="current?.state !== 'cancelled'" :title="WORDS.cancelSubscription" @open="isCancelAsked = true" />
  </SettingsGroup>

  <PageNote v-if="sub.state.problem.value" tone="alarm" role="alert">{{ sub.state.problem.value }}</PageNote>

  <SettingsGroup v-if="isRestoreShown" :class="{ 'subscription-page__arrived': isAwaited }">
    <ValueRow
      :title="WORDS.restorePurchases"
      :detail="restoreDetail"
      is-detail-wrapped
      :aria-disabled="isBusy || undefined"
      data-testid="restore-purchases"
      @open="onRestore"
    />
  </SettingsGroup>
  <RestoreNoticeSheet v-if="restoreNotice" :notice="restoreNotice" @close="restore.closeNotice()" />
  <SettingsGroup>
    <ValueRow :title="WORDS.termsOfUse" @open="emit('open-link', legal.terms)" />
    <ValueRow :title="WORDS.privacyPolicy" @open="emit('open-link', legal.privacy)" />
  </SettingsGroup>

  <ActionSheet
    v-model:open="isCancelAsked"
    :title="WORDS.cancelQuestion"
    :detail="cancelText"
    :items="[]"
    :cancel-label="WORDS.keepSubscription"
    :done-label="WORDS.cancelSubscription"
    done-tone="alarm"
    @done="onManage"
  />
</template>

<style scoped>
.subscription-page__arrived {
  animation: subscription-page-arrive var(--numen-motion-page) ease-out;
}

@keyframes subscription-page-arrive {
  from {
    opacity: 0;
  }
}
</style>
