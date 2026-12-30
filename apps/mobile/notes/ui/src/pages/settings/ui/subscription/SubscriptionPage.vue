<script setup lang="ts">
/**
 * The page of the subscription, as Numen Account reads it. Without one, or after it expired: what Numen Sync gives and
 * the plans with the prices of the store, or, on a phone without an identity, the row that starts the creation of one.
 * With one: its plan, the date it renews or ends, unless its payment failed, and the space used. One bought in the store
 * of the phone, unless another person pays it, has rows that open its page there: renewing a cancelled one, updating the
 * payment method after a failed payment, managing it, and cancelling it, which asks first. Nothing is changed in the app.
 * A subscription bought elsewhere has no such row, and the page does not say where it is managed: the stores forbid
 * leading to another way to pay. Always: the terms and the privacy policy, which open in the browser.
 * While it is not known whether there is a subscription, cards of the final size with skeletons stand in place of the
 * plan and of the rows under it, and what arrives after them fades in. The usage of the allowance is read when the page
 * opens, and shown with and without a subscription; until it is known its card has skeletons, except on a phone without
 * an identity, which has no allowance.
 * Changing the plan is not wired, so its row stays hidden; the page of plans is kept for it. Without a subscription, or
 * after it expired, a row restores a purchase, and a sheet gives the reason when nothing was restored; on a phone
 * without an identity the row opens the page of the identity. The row is hidden while the store cannot be reached.
 */
import { computed, ref } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { formatBytes, reportFailure, runInBackground } from '@numen/ui'
import { formatSubscriptionDate } from '@/entities/subscription'
import { useUsage, type UsageApi } from '@/entities/usage'
import { isStoreUnavailable, RestoreNoticeSheet, type StoreApi } from '@/features/store-purchase'
import { t } from '@/shared/lib/t'
import type { SubscriptionState } from '../../model/useSubscription'
import SubscriptionPlaceholder from './SubscriptionPlaceholder.vue'
import SubscriptionPlans from './SubscriptionPlans.vue'
import UsageCard from './UsageCard.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sub: SubscriptionState
  legal: { readonly terms: string; readonly privacy: string }
  store: StoreApi
  usage: UsageApi
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [page: string]; create: []; 'open-link': [url: string] }>()

/* --------------------------------- State ---------------------------------- */
const current = computed(() => props.sub.state.subscription.value)
const { usage: used } = useUsage(props.usage, ref(true))
const isKnown = computed(() => current.value !== undefined)
const isAwaited = !isKnown.value
const isBuying = computed(() => props.sub.isBuying.value)
const isManagedHere = computed(
  () =>
    current.value?.store === props.store.name && props.sub.state.choice.value?.role !== 'member',
)
const isPaymentFailed = computed(
  () => current.value?.state === 'paymentFailed' || current.value?.state === 'onHold',
)
const isCancelAsked = ref(false)
const isPlanChoiceShown = false
const planName = computed(() => props.sub.plan.value?.name ?? '')
const productId = computed(() => props.sub.plan.value?.storeProduct?.productId ?? '')
const { isBusy, isPaidForOtherIdentity, notice, restore } = props.sub.purchase
const { notice: restoreNotice } = restore
const isRestoreShown = computed(
  () => isBuying.value && !(notice.value && isStoreUnavailable(notice.value)),
)
const restoreDetail = computed(() =>
  isPaidForOtherIdentity.value ? t('settings.subscription.moveDetail') : '',
)
const date = computed(() => formatSubscriptionDate(current.value?.date ?? ''))
const storage = computed(() =>
  t('subscription.storage', {
    used: formatBytes(current.value?.usedBytes ?? 0),
    total: formatBytes(current.value?.quotaBytes ?? 0),
  }),
)
const cancelText = computed(() => {
  const isDated = current.value?.state !== 'onHold' && date.value !== ''
  return isDated
    ? t('settings.subscription.cancelText', { date: date.value })
    : t('settings.subscription.cancelTextOnHold')
})

/* -------------------------------- Handlers -------------------------------- */
function onRestore(): void {
  if (props.sub.hasNoIdentity.value) emit('open', 'account')
  else runInBackground(restore.start(), reportFailure)
}

function onManage(): void {
  watchOpening(props.store.openManagement(productId.value))
}

function onUpdatePaymentMethod(): void {
  watchOpening(props.store.openPaymentMethod(productId.value))
}

/* -------------------------------- Helpers --------------------------------- */
function watchOpening(opening: ReturnType<StoreApi['openManagement']>): void {
  const opened = opening.then((answer) => {
    if (!answer.ok) throw new Error(answer.error)
  })
  runInBackground(opened, reportFailure)
}
</script>

<template>
  <SubscriptionPlaceholder v-if="!isKnown" card="plan" data-testid="subscription-placeholder" />
  <PageNote v-else-if="isBuying" is-intro :class="{ 'subscription-page__arrived': isAwaited }">
    {{ t('settings.subscription.about') }}
  </PageNote>
  <SettingsGroup
    v-else-if="current"
    :title="t('settings.subscription.currentPlan')"
    :class="{ 'subscription-page__arrived': isAwaited }"
  >
    <ValueRow :title="t('settings.subscription.plan')" :value="planName" is-static />
    <ValueRow
      v-if="!isPaymentFailed"
      :title="
        current.state === 'cancelled'
          ? t('settings.subscription.ends')
          : t('settings.subscription.renews')
      "
      :detail="current.state === 'cancelled' ? t('settings.subscription.wontRenew') : ''"
      :value="date"
      is-static
    />
    <ValueRow :title="t('settings.subscription.storage')" :value="storage" is-static />
  </SettingsGroup>

  <UsageCard v-if="used || !sub.hasNoIdentity.value" :usage="used" />

  <SubscriptionPlaceholder v-if="!isKnown" card="actions" />
  <template v-else-if="isBuying">
    <SettingsGroup v-if="sub.hasNoIdentity.value">
      <ValueRow :title="t('settings.identity.create')" @open="emit('create')" />
    </SettingsGroup>
    <SubscriptionPlans v-else :sub="sub" />
  </template>
  <SettingsGroup v-else-if="isManagedHere" :class="{ 'subscription-page__arrived': isAwaited }">
    <ValueRow
      v-if="isPaymentFailed"
      :title="t('settings.subscription.updatePaymentMethod')"
      @open="onUpdatePaymentMethod"
    />
    <ValueRow
      v-if="current?.state === 'cancelled'"
      :title="t('settings.subscription.renewPlan', { name: planName })"
      @open="onManage"
    />
    <ValueRow
      v-else-if="isPlanChoiceShown"
      :title="t('settings.subscription.changePlan')"
      @open="emit('open', 'plans')"
    />
    <ValueRow :title="t('settings.subscription.manageInStore')" @open="onManage" />
    <ValueRow
      v-if="current?.state !== 'cancelled'"
      :title="t('settings.subscription.cancel')"
      @open="isCancelAsked = true"
    />
  </SettingsGroup>

  <SettingsGroup v-if="isRestoreShown" :class="{ 'subscription-page__arrived': isAwaited }">
    <ValueRow
      :title="t('settings.subscription.restorePurchases')"
      :detail="restoreDetail"
      is-detail-wrapped
      :aria-disabled="isBusy || undefined"
      data-testid="restore-purchases"
      @open="onRestore"
    />
  </SettingsGroup>
  <RestoreNoticeSheet v-if="restoreNotice" :notice="restoreNotice" @close="restore.closeNotice()" />
  <SettingsGroup>
    <ValueRow
      :title="t('settings.subscription.termsOfUse')"
      @open="emit('open-link', legal.terms)"
    />
    <ValueRow
      :title="t('settings.subscription.privacyPolicy')"
      @open="emit('open-link', legal.privacy)"
    />
  </SettingsGroup>

  <ActionSheet
    v-model:open="isCancelAsked"
    :title="t('settings.subscription.cancelQuestion')"
    :detail="cancelText"
    :items="[]"
    :cancel-label="t('settings.subscription.keep')"
    :done-label="t('settings.subscription.cancel')"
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
