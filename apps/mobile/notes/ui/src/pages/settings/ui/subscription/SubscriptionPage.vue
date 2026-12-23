<script setup lang="ts">
/**
 * The page of the subscription, as Numen Account reads it. Without one, or after it expired: what Numen Sync gives and
 * the plans. With one: its plan, the date it renews or ends and the space used; then changing the plan (a page), or
 * renewing a cancelled one, managing it in the store, and cancelling it, which asks first. A failed payment adds
 * updating the payment method. Always: restoring a purchase made with the store account, and the terms and the privacy
 * policy, which open in the browser. No payment is connected yet: buying, changing, renewing, managing, cancelling and
 * restoring only show their rows and sheets.
 * While it is not known whether there is a subscription, cards of the final size with skeletons stand in place of the
 * plan and of the rows under it, and what arrives after them fades in. The usage of the allowance is read when the page
 * opens, and shown with and without a subscription; until it is known its card has skeletons, except on a phone without
 * an identity, which has no allowance.
 * The plans and Change plan stay hidden until Play Billing is wired (#4671); the page of plans is kept for that.
 */
import { computed, ref } from 'vue'
import { ActionSheet, PageNote, SettingsGroup, ValueRow } from '@numen/mobile-ui'
import { useUsage, type UsageApi } from '@/entities/usage'
import type { SubscriptionState } from '../../model/useSubscription'
import { WORDS } from '../../words'
import SubscriptionPlaceholder from './SubscriptionPlaceholder.vue'
import SubscriptionPlans from './SubscriptionPlans.vue'
import UsageCard from './UsageCard.vue'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  sub: SubscriptionState
  legal: { readonly terms: string; readonly privacy: string }
  usage: UsageApi
}>()

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [page: string]; 'open-link': [url: string] }>()

/* --------------------------------- State ---------------------------------- */
const current = computed(() => props.sub.state.subscription.value)
const { usage: used } = useUsage(props.usage, ref(true))
const isKnown = computed(() => current.value !== undefined)
const isAwaited = !isKnown.value
const isBuying = computed(() => current.value === null || current.value?.state === 'expired')
const isCancelAsked = ref(false)
const isPlanChoiceShown = false
const planName = computed(() => {
  const plan = props.sub.plan.value
  return plan ? WORDS.planName(plan.name, plan.isYearly) : ''
})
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
    <SubscriptionPlans v-if="isPlanChoiceShown" :sub="sub" />
  </template>
  <SettingsGroup v-else-if="current" :class="{ 'subscription-page__arrived': isAwaited }">
    <ValueRow v-if="current.state === 'paymentFailed'" :title="WORDS.updatePaymentMethod" />
    <ValueRow v-if="current.state === 'cancelled'" :title="WORDS.renewPlan(planName)" />
    <ValueRow v-else-if="isPlanChoiceShown" :title="WORDS.changePlan" @open="emit('open', 'plans')" />
    <ValueRow :title="WORDS.manageInStore" />
    <ValueRow v-if="current.state !== 'cancelled'" :title="WORDS.cancelSubscription" @open="isCancelAsked = true" />
  </SettingsGroup>

  <PageNote v-if="sub.state.problem.value" tone="alarm" role="alert">{{ sub.state.problem.value }}</PageNote>

  <SettingsGroup>
    <ValueRow :title="WORDS.restorePurchases" :detail="WORDS.restorePurchasesDetail" data-testid="restore-purchases" />
  </SettingsGroup>
  <SettingsGroup>
    <ValueRow :title="WORDS.termsOfUse" @open="emit('open-link', legal.terms)" />
    <ValueRow :title="WORDS.privacyPolicy" @open="emit('open-link', legal.privacy)" />
  </SettingsGroup>

  <ActionSheet
    v-model:open="isCancelAsked"
    :title="WORDS.cancelQuestion"
    :detail="WORDS.cancelText(current?.date ?? '')"
    :items="[]"
    :cancel-label="WORDS.keepSubscription"
    :done-label="WORDS.cancelSubscription"
    done-tone="alarm"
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
